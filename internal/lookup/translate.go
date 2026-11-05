package lookup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
)

// Sense é uma definição pronta para exibir, já com a classe gramatical.
type Sense struct {
	PartOfSpeech string `json:"partOfSpeech"`
	Definition   string `json:"definition"`
	Example      string `json:"example,omitempty"`
}

// Senses escolhe até 2 definições por classe e 4 no total: o overlay é para
// consulta rápida, e menos linhas deixam a tradução pela IA mais rápida.
func Senses(entries []Entry) []Sense {
	var out []Sense

	for _, e := range entries {
		for _, m := range e.Meanings {
			for i, d := range m.Definitions {
				if i == 2 || len(out) == 4 {
					break
				}

				out = append(out, Sense{PartOfSpeech: m.PartOfSpeech, Definition: d.Definition, Example: d.Example})
			}
		}
	}

	return out
}

// partsOfSpeech traduz as classes que o dictionaryapi.dev usa; o que não está
// aqui aparece em inglês.
var partsOfSpeech = map[Lang]map[string]string{
	LangPT: {
		"noun": "substantivo", "verb": "verbo", "adjective": "adjetivo", "adverb": "advérbio",
		"pronoun": "pronome", "preposition": "preposição", "conjunction": "conjunção",
		"interjection": "interjeição", "article": "artigo", "determiner": "determinante",
		"numeral": "numeral", "proper noun": "nome próprio", "phrase": "expressão", "abbreviation": "abreviação",
	},
}

func PartOfSpeech(pos string, lang Lang) string {
	if t, ok := partsOfSpeech[lang][pos]; ok {
		return t
	}

	return pos
}

// ErrBadTranslation: a IA não devolveu uma linha numerada para cada texto.
var ErrBadTranslation = errors.New("translation doesn't match the input")

var numbered = regexp.MustCompile(`^\s*(\d+)[.)]\s*(.+)$`)

// Translate traduz textos curtos do inglês para lang, na mesma ordem.
func (s Service) Translate(ctx context.Context, log *slog.Logger, texts []string, lang Lang) ([]string, error) {
	if s.LLM == nil {
		return nil, ErrNoLLM
	}

	lang = NormalizeLang(lang)

	var in, out strings.Builder
	for i, t := range texts {
		fmt.Fprintf(&in, "%d. %s\n", i+1, t)
	}

	// Mesma armadilha do Explain: o idioma vai também na mensagem do usuário.
	fmt.Fprintf(&in, "Translate into %s.", langNames[lang])

	err := s.LLM.Stream(ctx, log.With("lang", lang), translatePrompt(lang), in.String(), func(c string) { out.WriteString(c) })
	if err != nil {
		return nil, err
	}

	return parseNumbered(out.String(), len(texts))
}

// parseNumbered exige uma linha para cada número de 1 a n; linhas extras são ignoradas.
func parseNumbered(text string, n int) ([]string, error) {
	got := make([]string, n)

	for line := range strings.Lines(text) {
		m := numbered.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}

		if i, _ := strconv.Atoi(m[1]); i >= 1 && i <= n {
			got[i-1] = strings.TrimSpace(m[2])
		}
	}

	for _, t := range got {
		if t == "" {
			return nil, ErrBadTranslation
		}
	}

	return got, nil
}

func translatePrompt(lang Lang) string {
	return fmt.Sprintf(`You translate English dictionary definitions into %s for a language learner.
Each line of the user message is numbered. Answer with the same numbers, one line each, in the form "1. <translation>".
Keep each translation short and faithful. No other text, no quotes, no markdown symbols.`, langNames[lang])
}
