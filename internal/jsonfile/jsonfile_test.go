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
