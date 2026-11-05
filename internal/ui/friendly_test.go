package ui

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"translator-overlay/internal/lookup"
)

func TestFriendly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		err      error
		messages map[error]string
		want     string
	}{
		{name: "wrapped kind", err: fmt.Errorf("dictionary: %w: 502 Bad Gateway", lookup.ErrUnavailable), messages: dictMessages, want: dictMessages[lookup.ErrUnavailable]},
		{name: "unknown error falls back", err: errors.New("boom"), messages: dictMessages, want: dictMessages[nil]},
		{name: "kind missing from map falls back", err: lookup.ErrAuth, messages: dictMessages, want: dictMessages[nil]},
		{name: "AI not configured", err: lookup.ErrNoLLM, messages: aiMessages, want: aiMessages[lookup.ErrNoLLM]},
		{name: "AI model not found", err: fmt.Errorf("x: %w", lookup.ErrModelNotFound), messages: aiMessages, want: aiMessages[lookup.ErrModelNotFound]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, friendly(tt.err, tt.messages))
		})
	}
}
