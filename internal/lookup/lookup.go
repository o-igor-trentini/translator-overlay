// Package lookup is the core: it defines the ports adapters implement and the
// rules for explaining a word. It depends on no framework, HTTP client or SDK.
package lookup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// Entry is one dictionary result, shaped for display.
type Entry struct {
	Word     string    `json:"word"`
	Phonetic string    `json:"phonetic"`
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

// Explain streams an explanation of word written in lang ("pt" or "en");
// length "short" asks for just the main meaning.
func (s Service) Explain(ctx context.Context, log *slog.Logger, word, lang, length string, onText func(string)) error {
	if s.LLM == nil {
		return ErrNoLLM
	}
	lang = NormalizeLang(lang)
	log = log.With("lang", lang, "length", length)
	// O idioma vai também na mensagem do usuário: modelos pequenos (gemma3:4b)
	// ignoram o do prompt de sistema e respondem em inglês.
	user := fmt.Sprintf("Word: %s\nAnswer in %s.", word, langNames[lang])
	return s.LLM.Stream(ctx, log, systemPrompt(lang, length == "short"), user, onText)
}

var langNames = map[string]string{"pt": "Brazilian Portuguese", "en": "English"}

// PromptVersion muda junto com o prompt, para o histórico não servir
// explicações geradas pelo prompt antigo.
const PromptVersion = "3"

// Resposta modelo no idioma pedido: sem ela, modelos pequenos (gemma3:4b)
// respondem em inglês e variam maiúsculas e aspas. As linhas extras só entram
// na explicação longa.
var examples = map[string]struct{ short, long string }{
	"pt": {
		short: "MEANING: (substantivo, informal, britânico) cara, sujeito\nEXAMPLE: That bloke over there owes me twenty quid.\nEXAMPLE: He's a decent bloke, you'll like him.",
		long:  "\nEXAMPLE: Some bloke at the pub told me about it.\nPHRASE: a good bloke — um cara gente boa",
	},
	"en": {
		short: "MEANING: (noun, informal, british) a man, a guy\nEXAMPLE: That bloke over there owes me twenty quid.\nEXAMPLE: He's a decent bloke, you'll like him.",
		long:  "\nEXAMPLE: Some bloke at the pub told me about it.\nPHRASE: a good bloke — a nice, decent man",
	},
}

// NormalizeLang returns lang if supported, else the default "pt".
func NormalizeLang(lang string) string {
	if _, ok := langNames[lang]; ok {
		return lang
	}
	return "pt"
}

// systemPrompt pede um template de linhas rotuladas. O frontend monta as seções
// a partir desses rótulos, então mudar um deles exige mudar o index.html junto.
func systemPrompt(lang string, short bool) string {
	meanings, exampleLines, phrases := "1 line, the most common meaning", "2 lines", ""
	sample := examples[lang].short
	if !short {
		meanings, exampleLines = "1 line per common meaning, most frequent first, at most 4", "3 or 4 lines"
		phrases = "PHRASE: <common expression or collocation with the word> — <its meaning>   (up to 3 lines; leave them out if there are none)\n"
		sample += examples[lang].long
	}
	return fmt.Sprintf(`You help a learner who meets unknown English words in subtitles of films and series.
Answer about the word or expression the user sends, using only the lines below. Start each line with its label exactly as shown.
CORRECTION: <the intended word>   (only when the input is misspelled; otherwise leave this line out)
MEANING: (<part of speech>, <register>) <short meaning>   (%s)
EXAMPLE: <natural English sentence, like dialogue from a series>   (%s)
%sWrite the part of speech, the register and every meaning in %s; only example sentences and expressions stay in English.
Register is formal, neutral, informal or slang, plus British or American when it matters.
Write the part of speech and the register in lowercase. No other text, no quotes, no markdown symbols.

Example answer for the word "bloke":
%s`, meanings, exampleLines, phrases, langNames[lang], sample)
}
