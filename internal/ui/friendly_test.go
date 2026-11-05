package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/lookup"
)

func TestFriendly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		err   error
		codes map[error]string
		want  string
	}{
		{name: "wrapped kind", err: fmt.Errorf("dictionary: %w: 502 Bad Gateway", lookup.ErrUnavailable), codes: dictCodes, want: dictCodes[lookup.ErrUnavailable]},
		{name: "unknown error falls back", err: errors.New("boom"), codes: dictCodes, want: dictCodes[nil]},
		{name: "kind missing from map falls back", err: lookup.ErrAuth, codes: dictCodes, want: dictCodes[nil]},
		{name: "AI not configured", err: lookup.ErrNoLLM, codes: aiCodes, want: aiCodes[lookup.ErrNoLLM]},
		{name: "AI model not found", err: fmt.Errorf("x: %w", lookup.ErrModelNotFound), codes: aiCodes, want: aiCodes[lookup.ErrModelNotFound]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, friendly(tt.err, tt.codes))
		})
	}
}

func TestSettingsError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want SettingsError
	}{
		{name: "known error sends code", err: errNoShortcut, want: SettingsError{Code: "noShortcut"}},
		{name: "unknown error sends detail", err: errors.New(`provider "anthropic" needs an API key`), want: SettingsError{Detail: `provider "anthropic" needs an API key`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, settingsError(tt.err))
		})
	}
}

// Todo código que o Go manda precisa de frase no frontend, senão a UI mostra a chave crua.
func TestCodesHaveTranslations(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("../../frontend/js/i18n.js")
	require.NoError(t, err)
	tests := []struct {
		name   string
		prefix string
		codes  map[error]string
	}{
		{name: "dictionary", prefix: "dict.err.", codes: dictCodes},
		{name: "AI", prefix: "ai.err.", codes: aiCodes},
		{name: "settings", prefix: "set.err.", codes: settingsCodes},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, code := range tt.codes {
				// Uma vez em cada idioma, en e pt.
				assert.Equal(t, 2, strings.Count(string(src), `"`+tt.prefix+code+`"`), code)
			}
		})
	}
	assert.Equal(t, 2, strings.Count(string(src), `"set.err.clearHistory"`))
}
