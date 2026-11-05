package jsonfile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sub", "f.json")

	got := map[string]int{"keep": 1}
	require.NoError(t, Read(path, &got), "arquivo inexistente não é erro")
	assert.Equal(t, map[string]int{"keep": 1}, got)

	require.NoError(t, Write(path, map[string]int{"a": 2}))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	got = nil
	require.NoError(t, Read(path, &got))
	assert.Equal(t, map[string]int{"a": 2}, got)
}

func TestErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Um arquivo no lugar da pasta impede criar o diretório e ler.
	blocker := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(blocker, []byte("{"), 0o600))

	tests := []struct {
		name string
		run  func() error
	}{
		{name: "read corrupt file", run: func() error { var v map[string]int; return Read(blocker, &v) }},
		{name: "read under a file", run: func() error { var v map[string]int; return Read(filepath.Join(blocker, "x.json"), &v) }},
		{name: "write under a file", run: func() error { return Write(filepath.Join(blocker, "x.json"), 1) }},
		{name: "write value JSON can't hold", run: func() error { return Write(filepath.Join(dir, "ch.json"), make(chan int)) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Error(t, tt.run())
		})
	}
}
