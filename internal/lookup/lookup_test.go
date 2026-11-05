package lookup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLLM records the system prompt it was sent.
type fakeLLM struct{ system string }

func (f *fakeLLM) Stream(_ context.Context, system, _ string, _ func(string)) error {
	f.system = system
	return nil
}

func TestExplain(t *testing.T) {
	tests := []struct {
		name       string
		llm        *fakeLLM // nil: no AI configured
		lang       string
		length     string
		wantErr    error
		wantPrompt string
	}{
		{name: "nil LLM asks to configure AI", length: "long", wantErr: ErrNoLLM},
		{name: "long", llm: &fakeLLM{}, lang: "pt", length: "long", wantPrompt: systemPrompt("pt", false)},
		{name: "short", llm: &fakeLLM{}, lang: "pt", length: "short", wantPrompt: systemPrompt("pt", true)},
		{name: "unknown length is long", llm: &fakeLLM{}, lang: "en", length: "huge", wantPrompt: systemPrompt("en", false)},
		{name: "unknown lang falls back to pt", llm: &fakeLLM{}, lang: "xx", length: "short", wantPrompt: systemPrompt("pt", true)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := Service{}
			if tt.llm != nil {
				svc.LLM = tt.llm
			}
			err := svc.Explain(t.Context(), "word", tt.lang, tt.length, func(string) {})
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantPrompt, tt.llm.system)
		})
	}
}

func TestSystemPromptLengthsDiffer(t *testing.T) {
	assert.NotEqual(t, systemPrompt("pt", true), systemPrompt("pt", false))
}
