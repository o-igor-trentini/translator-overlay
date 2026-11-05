package lookup

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// replyLLM responde sempre o mesmo texto, ou err.
type replyLLM struct {
	reply string
	err   error
	user  string
}

func (r *replyLLM) Stream(_ context.Context, _ *slog.Logger, _, user string, onText func(string)) error {
	r.user = user
	if r.err != nil {
		return r.err
	}

	onText(r.reply)

	return nil
}

func TestSenses(t *testing.T) {
	t.Parallel()

	defs := func(n int) []Definition {
		out := make([]Definition, n)
		for i := range out {
			out[i] = Definition{Definition: string(rune('a' + i))}
		}

		return out
	}

	tests := []struct {
		name    string
		entries []Entry
		want    []string // classe:definição
	}{
		{name: "no entries", want: nil},
		{name: "at most 2 per part of speech", entries: []Entry{{Meanings: []Meaning{{PartOfSpeech: "noun", Definitions: defs(3)}}}}, want: []string{"noun:a", "noun:b"}},
		{
			name: "at most 4 in total, across entries",
			entries: []Entry{
				{Meanings: []Meaning{{PartOfSpeech: "noun", Definitions: defs(2)}, {PartOfSpeech: "verb", Definitions: defs(1)}}},
				{Meanings: []Meaning{{PartOfSpeech: "adjective", Definitions: defs(2)}}},
			},
			want: []string{"noun:a", "noun:b", "verb:a", "adjective:a"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got []string
			for _, s := range Senses(tt.entries) {
				got = append(got, s.PartOfSpeech+":"+s.Definition)
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPartOfSpeech(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, pos string
		lang      Lang
		want      string
	}{
		{name: "pt known", pos: "noun", lang: LangPT, want: "substantivo"},
		{name: "pt unknown stays", pos: "suffix", lang: LangPT, want: "suffix"},
		{name: "en unchanged", pos: "noun", lang: LangEN, want: "noun"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, PartOfSpeech(tt.pos, tt.lang))
		})
	}
}

func TestTranslate(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")

	tests := []struct {
		name    string
		llm     *replyLLM // nil: sem IA configurada
		want    []string
		wantErr error
	}{
		{name: "no LLM", wantErr: ErrNoLLM},
		{name: "numbered lines in order", llm: &replyLLM{reply: "1. um homem\n2) um cara\n"}, want: []string{"um homem", "um cara"}},
		{name: "out of order and extra text", llm: &replyLLM{reply: "Aqui está:\n2. um cara\n1. um homem\n3. sobra"}, want: []string{"um homem", "um cara"}},
		{name: "missing line", llm: &replyLLM{reply: "1. um homem"}, wantErr: ErrBadTranslation},
		{name: "LLM error passes through", llm: &replyLLM{err: boom}, wantErr: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var svc Service
			if tt.llm != nil {
				svc.LLM = tt.llm
			}

			got, err := svc.Translate(t.Context(), slog.New(slog.DiscardHandler), []string{"a man", "a guy"}, LangPT)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)

			if tt.llm != nil {
				assert.Equal(t, "1. a man\n2. a guy\nTranslate into Brazilian Portuguese.", tt.llm.user)
			}
		})
	}
}
