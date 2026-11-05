package bootstrap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/adapters/anthropic"
	"translator-overlay/internal/adapters/openaicompat"
	"translator-overlay/internal/config"
)

func TestNewLLM(t *testing.T) {
	tests := []struct {
		name    string
		ai      config.AI
		want    any // nil when an error is expected
		wantErr bool
	}{
		{name: "zero config is local Ollama", ai: config.AI{}, want: &openaicompat.Client{}},
		{name: "openai", ai: config.AI{Provider: config.ProviderOpenAI, Model: "m", APIKey: "k"}, want: &openaicompat.Client{}},
		{name: "openai-compatible", ai: config.AI{Provider: config.ProviderOpenAICompatible, BaseURL: "http://x/v1", Model: "m"}, want: &openaicompat.Client{}},
		{name: "anthropic", ai: config.AI{Provider: config.ProviderAnthropic, APIKey: "k"}, want: &anthropic.Client{}},
		{name: "openai without key", ai: config.AI{Provider: config.ProviderOpenAI, Model: "m"}, wantErr: true},
		{name: "openai-compatible without baseURL", ai: config.AI{Provider: config.ProviderOpenAICompatible, Model: "m"}, wantErr: true},
		{name: "anthropic without key", ai: config.AI{Provider: config.ProviderAnthropic}, wantErr: true},
		{name: "unknown provider", ai: config.AI{Provider: "gemini"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			llm, err := NewLLM(tt.ai)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.IsType(t, tt.want, llm)
		})
	}
}
