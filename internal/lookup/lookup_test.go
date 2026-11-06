package lookup

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLLM records the prompts it was sent and logs once, so the test sees the
// attributes the Service added to the logger.
type fakeLLM struct{ system, user string }

func (f *fakeLLM) Stream(_ context.Context, log *slog.Logger, system, user string, _ func(string)) error {
	f.system, f.user = system, user

	log.Info("stream")

	return nil
}

func TestExplain(t *testing.T) {
	tests := []struct {
		name       string
		llm        *fakeLLM // nil: no AI configured
		lang       Lang
		length     Length
		wantErr    error
		wantPrompt string
		word       string // vazio: "word"
	}{
		{name: "nil LLM asks to configure AI", length: LengthLong, wantErr: ErrNoLLM},
		{name: "long", llm: &fakeLLM{}, lang: LangPT, length: LengthLong, wantPrompt: systemPrompt(LangPT, false)},
		{name: "short", llm: &fakeLLM{}, lang: LangPT, length: LengthShort, wantPrompt: systemPrompt(LangPT, true)},
		{name: "unknown length is long", llm: &fakeLLM{}, lang: LangEN, length: "huge", wantPrompt: systemPrompt(LangEN, false)},
		{name: "unknown lang falls back to pt", llm: &fakeLLM{}, lang: "xx", length: LengthShort, wantPrompt: systemPrompt(LangPT, true)},
		{name: "phrase", llm: &fakeLLM{}, word: "break a leg", lang: LangEN, length: LengthLong, wantPrompt: phrasePrompt(LangEN, false)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := Service{}
			if tt.llm != nil {
				svc.LLM = tt.llm
			}

			var buf bytes.Buffer

			log := slog.New(slog.NewJSONHandler(&buf, nil)).With("trace_id", "t1")

			word, label := cmp.Or(tt.word, "word"), "Word"
			if tt.word != "" {
				label = "Expression"
			}

			err := svc.Explain(t.Context(), log, word, tt.lang, tt.length, func(string) {})
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)

			var rec map[string]any
			require.NoError(t, json.Unmarshal(buf.Bytes(), &rec))
			assert.Equal(t, "t1", rec["trace_id"], "atributos de cima chegam ao LLM")
			assert.Equal(t, string(NormalizeLang(tt.lang)), rec["lang"])
			assert.Equal(t, tt.wantPrompt, tt.llm.system)
			assert.Equal(t, label+": "+word+"\nAnswer in "+langNames[NormalizeLang(tt.lang)]+".", tt.llm.user)
		})
	}
}

// Os rótulos são o contrato com o frontend, que monta as seções a partir deles.
func TestSystemPromptTemplate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		short      bool
		wantPhrase bool
		// Exemplos na resposta modelo; o modelo tende a copiar a quantidade.
		wantExamples int
	}{
		{name: "short", short: true, wantExamples: 2},
		{name: "long", short: false, wantPhrase: true, wantExamples: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := systemPrompt(LangPT, tt.short)
			for _, label := range []string{"NOT_ENGLISH:", "CORRECTION:", "MEANING:", "EXAMPLE:"} {
				assert.Contains(t, p, label)
			}

			assert.Equal(t, tt.wantPhrase, strings.Contains(p, "PHRASE:"))
			assert.Contains(t, p, "Brazilian Portuguese")
			assert.Contains(t, p, "(substantivo, informal, britânico)", "resposta modelo no idioma pedido")
			assert.Equal(t, tt.wantPhrase, strings.Contains(p, "um cara gente boa"), "linhas extras só na longa")
			sample := p[strings.Index(p, "Example answer"):]
			assert.Equal(t, tt.wantExamples, strings.Count(sample, "EXAMPLE: "))
		})
	}
}

func TestNotEnglish(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		wantLang string
		wantOK   bool
	}{
		{name: "marked", text: "NOT_ENGLISH: português", wantLang: "português", wantOK: true},
		{name: "lowercase label and spaces", text: "  not_english :  Portuguese \n", wantLang: "Portuguese", wantOK: true},
		{name: "after other lines", text: "CORRECTION: bom dia\nNOT_ENGLISH: português", wantLang: "português", wantOK: true},
		{name: "no language", text: "NOT_ENGLISH:", wantOK: true},
		{name: "normal answer", text: "MEANING: (substantivo, neutro) pomada\nEXAMPLE: Put some salve on it."},
		{name: "label only mentioned mid-line", text: "MEANING: not NOT_ENGLISH: x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lang, ok := NotEnglish(tt.text)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantLang, lang)
		})
	}
}

func TestIsPhrase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want bool
	}{
		{name: "word", in: "bloke", want: false},
		{name: "hyphen", in: "well-known", want: false},
		{name: "apostrophe", in: "don't", want: false},
		{name: "spaces around a word", in: "  bloke \n", want: false},
		{name: "phrase", in: "break a leg", want: true},
		{name: "tab", in: "give\tup", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, IsPhrase(tt.in))
		})
	}
}

func TestPhrasePromptTemplate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		short      bool
		wantPhrase bool
	}{
		{name: "short", short: true},
		{name: "long", short: false, wantPhrase: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := phrasePrompt(LangPT, tt.short)
			for _, label := range []string{"NOT_ENGLISH:", "CORRECTION:", "NOTE:", "MEANING:", "EXAMPLE:"} {
				assert.Contains(t, p, label)
			}

			assert.Equal(t, tt.wantPhrase, strings.Contains(p, "PHRASE:"))
			assert.Contains(t, p, "(expressão idiomática, informal)", "resposta modelo no idioma pedido")
			sample := p[strings.Index(p, "Example answer"):]
			assert.NotContains(t, sample, "CORRECTION:", "resposta modelo sem correção")
		})
	}
}

type fakeDict struct{ word string }

func (f *fakeDict) Lookup(_ context.Context, _ *slog.Logger, word string) ([]Entry, error) {
	f.word = word
	return []Entry{{Word: word}}, nil
}

func TestDefine(t *testing.T) {
	t.Parallel()

	dict := &fakeDict{}
	got, err := Service{Dict: dict}.Define(t.Context(), slog.New(slog.DiscardHandler), "bloke")
	require.NoError(t, err)
	assert.Equal(t, "bloke", dict.word)
	assert.Equal(t, []Entry{{Word: "bloke"}}, got)
}

func TestSections(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want map[string][]string
	}{
		{
			name: "labels in any case, in order",
			text: "MEANING: (noun) a man\nexample: He's a bloke.\nMEANING: a guy\n",
			want: map[string][]string{"MEANING": {"(noun) a man", "a guy"}, "EXAMPLE": {"He's a bloke."}},
		},
		{
			name: "unlabeled line continues the previous item",
			text: "EXAMPLE: That bloke over there\nowes me money.\n\nPHRASE: a good bloke — um cara legal",
			want: map[string][]string{"EXAMPLE": {"That bloke over there owes me money."}, "PHRASE": {"a good bloke — um cara legal"}},
		},
		{name: "text before any label is dropped", text: "Sure! Here it is.\nNOTE: unnatural", want: map[string][]string{"NOTE": {"unnatural"}}},
		{name: "empty", text: "", want: map[string][]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, Sections(tt.text))
		})
	}
}
