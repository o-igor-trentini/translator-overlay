// Package lookup is the core: it defines the ports adapters implement and the
// rules for explaining a word. It depends on no framework, HTTP client or SDK.
package lookup

import (
	"context"
	"errors"
	"fmt"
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
	Lookup(ctx context.Context, word string) ([]Entry, error)
}

// LLM is the port for any text-generation provider (local or remote).
type LLM interface {
	// Stream sends a system and user prompt and calls onText for each chunk of the reply.
	Stream(ctx context.Context, system, user string, onText func(string)) error
}

type Service struct {
	Dict Dictionary
	LLM  LLM
}

func (s Service) Define(ctx context.Context, word string) ([]Entry, error) {
	return s.Dict.Lookup(ctx, word)
}

// ErrNoLLM means the AI provider isn't configured correctly.
var ErrNoLLM = errors.New("AI isn't configured, fix it in Settings")

// Explain streams an explanation of word written in lang ("pt" or "en");
// length "short" asks for just the main meaning.
func (s Service) Explain(ctx context.Context, word, lang, length string, onText func(string)) error {
	if s.LLM == nil {
		return ErrNoLLM
	}
	return s.LLM.Stream(ctx, systemPrompt(NormalizeLang(lang), length == "short"), word, onText)
}

var langNames = map[string]string{"pt": "Brazilian Portuguese", "en": "English"}

// NormalizeLang returns lang if supported, else the default "pt".
func NormalizeLang(lang string) string {
	if _, ok := langNames[lang]; ok {
		return lang
	}
	return "pt"
}

func systemPrompt(lang string, short bool) string {
	if short {
		return fmt.Sprintf(`You help a learner who meets unknown English words in subtitles of films and series.
Explain the word or expression the user sends in at most 5 short lines: its most common meaning and where it is used (formal, informal, slang), then one natural example sentence.
Write the explanation in %s, but keep the example sentence in English.
If the input looks misspelled, say which word you think was meant and explain that one.
Plain text only, no markdown symbols.`, langNames[lang])
	}
	return fmt.Sprintf(`You help a learner who meets unknown English words in subtitles of films and series.
Explain the word or expression the user sends. Write the explanation in %s, but keep every example sentence in English.
Cover, briefly:
- each common meaning, with its part of speech, most frequent first
- where each meaning is used: formal, informal, slang, British or American, typical situations
- 2 or 3 natural example sentences, like dialogue from a series
- common expressions or collocations with the word, if any
If the input looks misspelled, say which word you think was meant and explain that one.
Plain text only, no markdown symbols; use short lines and blank lines between sections.`, langNames[lang])
}
