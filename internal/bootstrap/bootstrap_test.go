package bootstrap

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/config"
)

// build lê o config.json da pasta do usuário: usa t.Setenv, então não roda em paralelo.
func TestBuild(t *testing.T) {
	tests := []struct {
		name    string
		file    string // config.json; vazio: sem arquivo
		wantLLM bool
		wantLvl slog.Level
		wantErr bool
	}{
		{name: "no file uses defaults and local AI", wantLLM: true, wantLvl: slog.LevelInfo},
		{name: "saved level is applied", file: `{"logLevel":"DEBUG"}`, wantLLM: true, wantLvl: slog.LevelDebug},
		{name: "bad AI config still opens", file: `{"ai":{"provider":"anthropic"}}`, wantLvl: slog.LevelInfo},
		{name: "corrupt config fails", file: `{`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)            // macOS
			t.Setenv("XDG_CONFIG_HOME", dir) // Linux

			if tt.file != "" {
				path, err := config.Path()
				require.NoError(t, err)
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
				require.NoError(t, os.WriteFile(path, []byte(tt.file), 0o600))
			}

			level := new(slog.LevelVar)

			deps, err := build(slog.New(slog.DiscardHandler), level, fstest.MapFS{})
			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantLvl, level.Level())
			assert.Equal(t, tt.wantLLM, deps.Service.LLM != nil)
			assert.NotNil(t, deps.Service.Dict)
			assert.NotNil(t, deps.History)
			assert.NotNil(t, deps.Vocab)
			assert.NotNil(t, deps.Player)
			assert.NotEmpty(t, deps.DefaultShortcut)
			assert.Equal(t, deps.DefaultShortcut, deps.Config.Shortcut, "sem atalho salvo, vale o padrão do sistema")
		})
	}
}

func TestNewLoggerFollowsLevel(t *testing.T) {
	t.Parallel()

	level := new(slog.LevelVar)
	log := newLogger(level)
	assert.False(t, log.Enabled(t.Context(), slog.LevelDebug))
	level.Set(slog.LevelDebug)
	assert.True(t, log.Enabled(t.Context(), slog.LevelDebug), "o ajuste da tela vale sem recriar o logger")
}

// Usa t.Setenv, como o TestBuild: não roda em paralelo.
func TestBuildBacksUpUnreadableVocabulary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfgPath, err := config.Path()
	require.NoError(t, err)

	vocabPath := filepath.Join(filepath.Dir(cfgPath), "vocabulary.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(vocabPath), 0o700))
	require.NoError(t, os.WriteFile(vocabPath, []byte(`[{`), 0o600))

	deps, err := build(slog.New(slog.DiscardHandler), new(slog.LevelVar), fstest.MapFS{})
	require.NoError(t, err)
	assert.Empty(t, deps.Vocab.Words())

	backup, err := os.ReadFile(vocabPath + ".bad")
	require.NoError(t, err, "o arquivo ilegível fica guardado")
	assert.Equal(t, `[{`, string(backup))
	assert.NoFileExists(t, vocabPath)
}
