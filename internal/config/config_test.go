package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	saved := Default()
	saved.Shortcut, saved.Dictionary, saved.LogLevel = "Ctrl+T", false, slog.LevelDebug

	partial := Default()
	partial.Shortcut = "Ctrl+T"

	tests := []struct {
		name  string
		setup func(t *testing.T, path string) // nil leaves no file
		want  Config
	}{
		{name: "no file returns defaults", want: Default()},
		{
			name:  "round trip through Save",
			setup: func(t *testing.T, _ string) { require.NoError(t, saved.Save()) },
			want:  saved,
		},
		{
			name: "old file with some fields keeps defaults for the rest",
			setup: func(t *testing.T, path string) {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				require.NoError(t, os.WriteFile(path, []byte(`{"shortcut":"Ctrl+T"}`), 0o600))
			},
			want: partial,
		},
		{
			name: "log level is read by name",
			setup: func(t *testing.T, path string) {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				require.NoError(t, os.WriteFile(path, []byte(`{"logLevel":"WARN"}`), 0o600))
			},
			want: func() Config { c := Default(); c.LogLevel = slog.LevelWarn; return c }(),
		},
		{
			name: "theme is read",
			setup: func(t *testing.T, path string) {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				require.NoError(t, os.WriteFile(path, []byte(`{"theme":"dark"}`), 0o600))
			},
			want: func() Config { c := Default(); c.Theme = ThemeDark; return c }(),
		},
		{
			name: "history size is read",
			setup: func(t *testing.T, path string) {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				require.NoError(t, os.WriteFile(path, []byte(`{"historySize":25}`), 0o600))
			},
			want: func() Config { c := Default(); c.HistorySize = 25; return c }(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)            // macOS
			t.Setenv("XDG_CONFIG_HOME", dir) // Linux

			path, err := Path()
			require.NoError(t, err)

			if tt.setup != nil {
				tt.setup(t, path)
			}

			got, err := Load()
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
