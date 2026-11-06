// Package lookup is the core: it defines the ports adapters implement and the
// rules for explaining a word. It depends on no framework, HTTP client or SDK.
package lookup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"unicode"
)

// Entry is one dictionary result, shaped for display.
type Entry struct {
	Word     string    `json:"word"`
	Phonetic string    `json:"phonetic"`
	Audio    string    `json:"audio,omitempty"` // URL da pronúncia gravada; pode faltar
	Meanings []Meaning `json:"meanings"`
}

type Meaning struct {
	PartOfSpeech string       `json:"partOfSpeech"`
	Definitions  []Definition `json:"definitions"`
	Synonyms     []string     `json:"synonyms"`
}

type Definition struct {
	Definition string `json:"definition"`
	Example    string `json:"example"`
}

// Dictionary is the port for literal definitions.
type Dictionary interface {
	// Lookup returns nil, nil when the word isn't in the dictionary.
	Lookup(ctx context.Context, log *slog.Logger, word string) ([]Entry, error)
}

// LLM is the port for any text-generation provider (local or remote).
type LLM interface {
	// Stream sends a system and user prompt and calls onText for each chunk of the reply.
	Stream(ctx context.Context, log *slog.Logger, system, user string, onText func(string)) error
}

// Lang é o idioma da explicação e da interface.
type Lang string

const (
	LangPT Lang = "pt"
	LangEN Lang = "en"
)

// Length é o tamanho da explicação da IA.
type Length string

const (
	LengthShort Length = "short" // só o significado principal
	LengthLong  Length = "long"
)

type Service struct {
	Dict Dictionary
	LLM  LLM
}

func (s Service) Define(ctx context.Context, log *slog.Logger, word string) ([]Entry, error) {
	return s.Dict.Lookup(ctx, log, word)
}

// ErrNoLLM means the AI provider isn't configured correctly.
var ErrNoLLM = errors.New("AI isn't configured, fix it in Settings")

// Tipos de falha de integração. Os adapters embrulham o erro técnico com um
// destes (%w) para a UI escolher a mensagem amigável com errors.Is.
var (
	ErrUnavailable   = errors.New("service unavailable")
	ErrRateLimited   = errors.New("too many requests")
	ErrAuth          = errors.New("invalid API key")
	ErrModelNotFound = errors.New("model not found")
)

// Explain streams an explanation of word written in lang.
func (s Service) Explain(ctx context.Context, log *slog.Logger, word string, lang Lang, length Length, onText func(string)) error {
	if s.LLM == nil {
		return ErrNoLLM
	}

	lang = NormalizeLang(lang)
	phrase := IsPhrase(word)
	log = log.With("lang", lang, "length", length, "phrase", phrase)
	short := length == LengthShort

	prompt, label := systemPrompt(lang, short), "Word"
	if phrase {
		prompt, label = phrasePrompt(lang, short), "Expression"
	}

	// O idioma vai também na mensagem do usuário: modelos pequenos (gemma3:4b)
	// ignoram o do prompt de sistema e respondem em inglês.
	user := fmt.Sprintf("%s: %s\nAnswer in %s.", label, word, langNames[lang])

	return s.LLM.Stream(ctx, log, prompt, user, onText)
}

// IsPhrase: com espaço é frase ou expressão, que o dicionário não cobre.
// "well-known" e "don't" continuam palavra. O frontend usa a mesma regra (lookup.js).
func IsPhrase(s string) bool { return strings.ContainsFunc(strings.TrimSpace(s), unicode.IsSpace) }

var langNames = map[Lang]string{LangPT: "Brazilian Portuguese", LangEN: "English"}

// PromptVersion muda junto com o prompt, para o histórico não servir
// explicações geradas pelo prompt antigo.
const PromptVersion = "4"

// PhrasePromptVersion é o equivalente para frases. Separado para que mudar um
// prompt não descarte o cache do outro.
const PhrasePromptVersion = "p2"

// Resposta modelo no idioma pedido: sem ela, modelos pequenos (gemma3:4b)
// respondem em inglês e variam maiúsculas e aspas. As linhas extras só entram
// na explicação longa.
var examples = map[Lang]struct{ short, long string }{
	LangPT: {
		short: "MEANING: (substantivo, informal, britânico) cara, sujeito\nEXAMPLE: That bloke over there owes me twenty quid.\nEXAMPLE: He's a decent bloke, you'll like him.",
		long:  "\nEXAMPLE: Some bloke at the pub told me about it.\nPHRASE: a good bloke — um cara gente boa",
	},
	LangEN: {
		short: "MEANING: (noun, informal, british) a man, a guy\nEXAMPLE: That bloke over there owes me twenty quid.\nEXAMPLE: He's a decent bloke, you'll like him.",
		long:  "\nEXAMPLE: Some bloke at the pub told me about it.\nPHRASE: a good bloke — a nice, decent man",
	},
}

// notEnglishRule vale para os dois prompts. Palavra que existe em inglês segue
// o fluxo normal mesmo sendo comum em outro idioma ("salve" é pomada).
func notEnglishRule(lang Lang) string {
	return fmt.Sprintf(`NOT_ENGLISH: <the language it is, written in %s>   (only when the input is not English at all, like "bom dia" or "obrigado"; then write only this line)
`, langNames[lang])
}

var labelLine = regexp.MustCompile(`(?i)^\s*(CORRECTION|NOTE|MEANING|EXAMPLE|PHRASE)\s*:\s*(.*)$`)

// Sections separa a resposta da IA pelos rótulos do template (MEANING, EXAMPLE,
// PHRASE...), na ordem em que vieram. Como no frontend (explain.js), linha sem
// rótulo continua a anterior: o modelo às vezes quebra uma frase em duas.
func Sections(text string) map[string][]string {
	out := map[string][]string{}
	last := ""

	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)

		if m := labelLine.FindStringSubmatch(line); m != nil {
			last = strings.ToUpper(m[1])
			out[last] = append(out[last], strings.TrimSpace(m[2]))

			continue
		}

		if last != "" && line != "" {
			items := out[last]
			items[len(items)-1] += " " + line
		}
	}

	return out
}

var notEnglishLine = regexp.MustCompile(`(?im)^\s*NOT_ENGLISH\s*:\s*(.*)$`)

// NotEnglish diz se a resposta da IA marcou a busca como não inglesa e em
// qual idioma ela parece estar (pode vir vazio).
func NotEnglish(text string) (lang string, ok bool) {
	m := notEnglishLine.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}

	return strings.TrimSpace(m[1]), true
}

// NormalizeLang returns lang if supported, else LangPT.
func NormalizeLang(lang Lang) Lang {
	if _, ok := langNames[lang]; ok {
		return lang
	}

	return LangPT
}

// systemPrompt pede um template de linhas rotuladas. O frontend monta as seções
// a partir desses rótulos, então mudar um deles exige mudar o index.html junto.
func systemPrompt(lang Lang, short bool) string {
	meanings, exampleLines, phrases := "1 line, the most common meaning", "2 lines", ""

	sample := examples[lang].short
	if !short {
		meanings, exampleLines = "1 line per common meaning, most frequent first, at most 4", "3 or 4 lines"
		phrases = "PHRASE: <common expression or collocation with the word> — <its meaning>   (up to 3 lines; leave them out if there are none)\n"
		sample += examples[lang].long
	}

	return fmt.Sprintf(`You help a learner who meets unknown English words in subtitles of films and series.
Answer about the word or expression the user sends, using only the lines below. Start each line with its label exactly as shown.
%sCORRECTION: <the intended word>   (only when the input is misspelled; otherwise leave this line out)
MEANING: (<part of speech>, <register>) <short meaning>   (%s)
EXAMPLE: <natural English sentence, like dialogue from a series>   (%s)
%sWrite the part of speech, the register and every meaning in %s; only example sentences and expressions stay in English.
Register is formal, neutral, informal or slang, plus British or American when it matters.
Write the part of speech and the register in lowercase. No other text, no quotes, no markdown symbols.

Example answer for the word "bloke":
%s`, notEnglishRule(lang), meanings, exampleLines, phrases, langNames[lang], sample)
}

var phraseExamples = map[Lang]struct{ short, long string }{
	LangPT: {
		short: "MEANING: (expressão idiomática, informal) boa sorte, dito antes de uma apresentação\nEXAMPLE: Big night tonight, break a leg!\nEXAMPLE: She told me to break a leg before the audition.",
		long:  "\nMEANING: (expressão idiomática, informal) desejo de sucesso em qualquer desafio\nEXAMPLE: Break a leg out there, you've got this.\nPHRASE: knock 'em dead — arrase, faça sucesso",
	},
	LangEN: {
		short: "MEANING: (idiom, informal) good luck, said before a performance\nEXAMPLE: Big night tonight, break a leg!\nEXAMPLE: She told me to break a leg before the audition.",
		long:  "\nMEANING: (idiom, informal) a wish for success in any challenge\nEXAMPLE: Break a leg out there, you've got this.\nPHRASE: knock 'em dead — do brilliantly, impress everyone",
	},
}

// phrasePrompt usa os mesmos rótulos do systemPrompt, mais NOTE, para o
// frontend montar a resposta igual. Exemplos-modelo sem CORRECTION/NOTE: com
// eles, modelos pequenos passam a "corrigir" toda frase.
func phrasePrompt(lang Lang, short bool) string {
	meanings, exampleLines, phrases := "1 line, the main meaning", "2 lines", ""

	sample := phraseExamples[lang].short
	if !short {
		meanings, exampleLines = "1 line per meaning, most common first, at most 3", "3 or 4 lines"
		phrases = "PHRASE: <similar expression> — <its meaning>   (up to 3 lines; leave them out if there are none)\n"
		sample += phraseExamples[lang].long
	}

	return fmt.Sprintf(`You help a learner who meets unknown English sentences and expressions in subtitles of films and series.
First check whether the expression the user sends makes sense and sounds natural in English.
Answer using only the lines below. Start each line with its label exactly as shown.
%sCORRECTION: <the natural, correct version>   (only when the input is wrong, misspelled or unnatural; otherwise leave this line out)
NOTE: <one short sentence on what is wrong or unnatural>   (only together with CORRECTION, or when it makes no sense at all)
MEANING: (<kind: idiom, phrasal verb, collocation, slang, sentence>, <register>) <what it means>   (%s)
EXAMPLE: <natural English sentence, like dialogue from a series>   (%s)
%sWrite the kind, the register, notes and every meaning in %s; only example sentences and expressions stay in English.
Register is formal, neutral, informal or slang, plus British or American when it matters.
Write the kind and the register in lowercase. No other text, no quotes, no markdown symbols.

Example answer for "break a leg":
%s`, notEnglishRule(lang), meanings, exampleLines, phrases, langNames[lang], sample)
}
