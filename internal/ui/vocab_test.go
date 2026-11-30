package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/config"
	"translator-overlay/internal/history"
	"translator-overlay/internal/lookup"
)

func TestToggleVocab(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.ExplainLang = lookup.LangEN
	key := history.ExplainKey(lookup.PromptVersion, lookup.LangEN, cfg.ExplainLength)
	o, rec := newTestOverlay(t, &fakeDict{entries: bloke}, &fakeLLM{text: "MEANING: a man"}, cfg)

	o.lookup(LookupRequest{ID: 1, Word: "bloke", Lang: lookup.LangEN})
	rec.waitFor(t, evExplainEnd, 1)
	require.Eventually(t, func() bool {
		e, _ := o.history.Get("bloke")
		return e.Dict != nil && e.Explain[key] != ""
	}, time.Second, time.Millisecond)

	o.toggleVocab(VocabToggle{Word: "bloke", On: true})
	assert.Equal(t, []any{[]string{"bloke"}}, rec.named(evVocab))

	saved, ok := o.vocab.Get("bloke")
	require.True(t, ok)
	assert.Equal(t, bloke, saved.Dict)
	assert.Equal(t, "MEANING: a man", saved.Explain[key])

	t.Run("saved word answers from the vocabulary after leaving the history", func(t *testing.T) {
		require.NoError(t, o.history.Clear())

		dict := o.svc.Dict.(*fakeDict)
		calls := dict.calls

		o.lookup(LookupRequest{ID: 2, Word: "bloke", Lang: lookup.LangEN})
		rec.waitFor(t, evExplainEnd, 2)
		assert.Equal(t, calls, dict.calls, "sem consultar o dicionário de novo")
		assert.Equal(t, ExplainChunk{ID: 2, Text: "MEANING: a man"}, rec.named(evExplainChunk)[1])
	})

	t.Run("toggling off removes it", func(t *testing.T) {
		o.toggleVocab(VocabToggle{Word: "Bloke"})
		assert.Equal(t, []string{}, rec.named(evVocab)[1])
	})
}

func TestExportVocab(t *testing.T) {
	t.Parallel()

	cfg := config.Default() // explicação em pt
	o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{}, cfg)
	require.NoError(t, o.vocab.Update("bloke", func(e *history.Entry) {
		e.Dict = bloke
		e.Explain[history.ExplainKey(lookup.PromptVersion, cfg.ExplainLang, cfg.ExplainLength)] = "MEANING: (substantivo) cara\nEXAMPLE: He's a <nice>\tbloke."
	}))

	o.exportVocab()

	exported := rec.named(evVocabExported)
	require.Len(t, exported, 1)

	path := filepath.Join(o.downloads, vocabFile)
	assert.Equal(t, VocabExported{Path: path, Count: 1}, exported[0])

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "#separator:tab\n#html:true\nbloke\t/bləʊk/<br>(substantivo) cara<br><i>He&#39;s a &lt;nice&gt; bloke.</i>\n", string(got))

	t.Run("unwritable folder shows an error", func(t *testing.T) {
		o.downloads = filepath.Join(o.downloads, "missing")
		o.exportVocab()
		assert.Equal(t, []any{SettingsError{Code: "exportVocab"}}, rec.named(evSettingsError))
	})
}

func TestAnkiBack(t *testing.T) {
	t.Parallel()

	cfg := config.Default() // pt, longa
	current := history.ExplainKey(lookup.PromptVersion, lookup.LangPT, lookup.LengthLong)
	other := history.ExplainKey(lookup.PromptVersion, lookup.LangEN, lookup.LengthShort)
	noPhonetic := []lookup.Entry{{Word: "bloke", Meanings: bloke[0].Meanings}}

	tests := []struct {
		name  string
		entry history.Entry
		want  string
	}{
		{
			name:  "current explanation wins",
			entry: history.Entry{Word: "bloke", Explain: map[string]string{current: "MEANING: cara", other: "MEANING: a man"}},
			want:  "cara",
		},
		{
			name:  "falls back to another explanation",
			entry: history.Entry{Word: "bloke", Explain: map[string]string{other: "MEANING: a man\nEXAMPLE: Hi, bloke."}},
			want:  "a man<br><i>Hi, bloke.</i>",
		},
		{
			name:  "text outside the template goes as is",
			entry: history.Entry{Word: "bloke", Explain: map[string]string{current: "a man\nin the UK"}},
			want:  "a man<br>in the UK",
		},
		{
			name:  "no explanation uses the translated dictionary",
			entry: history.Entry{Word: "bloke", Dict: noPhonetic, DictTr: map[lookup.Lang][]string{lookup.LangPT: {"Um homem."}}},
			want:  "(substantivo) Um homem.",
		},
		{
			name:  "no translation keeps the english definition",
			entry: history.Entry{Word: "bloke", Dict: noPhonetic},
			want:  "(substantivo) A man.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ankiBack(tt.entry, cfg))
		})
	}
}
