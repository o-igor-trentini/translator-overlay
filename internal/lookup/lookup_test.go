package lookup

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLLM records the prompts it was sent.
type fakeLLM struct{ system, user string }

func (f *fakeLLM) Stream(_ context.Context, system, user string, _ func(string)) error {
	f.system, f.user = system, user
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
			assert.Equal(t, "Word: word\nAnswer in "+langNames[NormalizeLang(tt.lang)]+".", tt.llm.user)
		})
	}
}

// Os rótulos são o contrato com o frontend, que monta as seções a partir deles.
func TestSystemPromptTemplate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		short      bool
		wantPhrase bool
	}{
		{name: "short", short: true},
		{name: "long", short: false, wantPhrase: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := systemPrompt("pt", tt.short)
			for _, label := range []string{"CORRECTION:", "MEANING:", "EXAMPLE:"} {
				assert.Contains(t, p, label)
			}
			assert.Equal(t, tt.wantPhrase, strings.Contains(p, "PHRASE:"))
			assert.Contains(t, p, "Brazilian Portuguese")
		})
	}
}
