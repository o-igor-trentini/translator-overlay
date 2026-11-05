package history

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/lookup"
)

func TestUpdate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		limit int
		words []string // buscadas nesta ordem
		want  []string
	}{
		{name: "most recent first", limit: 10, words: []string{"a", "b", "c"}, want: []string{"c", "b", "a"}},
		{name: "repeat moves to top without duplicate", limit: 10, words: []string{"a", "b", "a"}, want: []string{"a", "b"}},
		{name: "case-insensitive keeps the latest spelling", limit: 10, words: []string{"Word", "other", "word"}, want: []string{"word", "other"}},
		{name: "drops the oldest past the limit", limit: 2, words: []string{"a", "b", "c"}, want: []string{"c", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s, err := Load(filepath.Join(t.TempDir(), "history.json"), tt.limit)
			require.NoError(t, err)

			for _, w := range tt.words {
				require.NoError(t, s.Update(w, nil))
			}

			assert.Equal(t, tt.want, s.Words())
		})
	}
}

func TestUpdateKeepsCachedData(t *testing.T) {
	t.Parallel()
	s, err := Load(filepath.Join(t.TempDir(), "history.json"), 10)
	require.NoError(t, err)

	dict := []lookup.Entry{{Word: "run"}}

	require.NoError(t, s.Update("run", func(e *Entry) { e.Dict = dict }))
	require.NoError(t, s.Update("run", func(e *Entry) { e.Explain[ExplainKey("1", lookup.LangPT, lookup.LengthLong)] = "correr" }))

	before, _ := s.Get("RUN")
	require.NoError(t, s.Update("run", func(e *Entry) { e.Explain[ExplainKey("1", lookup.LangEN, lookup.LengthShort)] = "to move fast" }))

	got, ok := s.Get("Run")
	require.True(t, ok)
	assert.Equal(t, dict, got.Dict)
	assert.Equal(t, map[string]string{"1/pt/long": "correr", "1/en/short": "to move fast"}, got.Explain)
	assert.Equal(t, map[string]string{"1/pt/long": "correr"}, before.Explain, "cópia de Get não muda depois")
}

func TestRemove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		remove string
		want   []string
	}{
		{name: "removes ignoring case", remove: "BOM DIA", want: []string{"run"}},
		{name: "missing word changes nothing", remove: "other", want: []string{"bom dia", "run"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "history.json")
			s, err := Load(path, 10)
			require.NoError(t, err)
			require.NoError(t, s.Update("run", nil))
			require.NoError(t, s.Update("bom dia", nil))

			require.NoError(t, s.Remove(tt.remove))
			assert.Equal(t, tt.want, s.Words())

			reloaded, err := Load(path, 10)
			require.NoError(t, err)
			assert.Equal(t, tt.want, reloaded.Words(), "gravado no arquivo")
		})
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		file    string // vazio: sem arquivo
		limit   int
		want    []string
		wantErr bool
	}{
		{name: "no file is empty", limit: 10, want: []string{}},
		{name: "reads saved order", file: `[{"word":"b"},{"word":"a"}]`, limit: 10, want: []string{"b", "a"}},
		{name: "smaller limit trims", file: `[{"word":"b"},{"word":"a"}]`, limit: 1, want: []string{"b"}},
		{name: "corrupt file starts empty", file: `{oops`, limit: 10, want: []string{}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "history.json")
			if tt.file != "" {
				require.NoError(t, os.WriteFile(path, []byte(tt.file), 0o600))
			}

			s, err := Load(path, tt.limit)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			require.NotNil(t, s)
			assert.Equal(t, tt.want, s.Words())
		})
	}
}

func TestPersistence(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sub", "history.json")
	s, err := Load(path, 10)
	require.NoError(t, err)
	require.NoError(t, s.Update("a", func(e *Entry) { e.Dict = []lookup.Entry{{Word: "a", Phonetic: "/a/"}} }))
	require.NoError(t, s.Update("b", func(e *Entry) { e.Explain["pt/short"] = "bê" }))

	reloaded, err := Load(path, 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"b", "a"}, reloaded.Words())
	a, _ := reloaded.Get("a")
	assert.Equal(t, "/a/", a.Dict[0].Phonetic)

	b, _ := reloaded.Get("b")
	assert.Equal(t, "bê", b.Explain["pt/short"])

	require.NoError(t, reloaded.SetLimit(1))

	trimmed, err := Load(path, 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"b"}, trimmed.Words(), "SetLimit grava o corte")

	require.NoError(t, trimmed.Clear())

	cleared, err := Load(path, 10)
	require.NoError(t, err)
	assert.Empty(t, cleared.Words(), "Clear grava o arquivo vazio")
}
