package bootstrap

import (
	"cmp"
	"fmt"

	"translator-overlay/internal/adapters/anthropic"
	"translator-overlay/internal/adapters/openaicompat"
	"translator-overlay/internal/config"
	"translator-overlay/internal/lookup"
)

// NewLLM maps config "ai.provider" to the adapter behind the lookup.LLM port.
func NewLLM(ai config.AI) (lookup.LLM, error) {
	provider := cmp.Or(ai.Provider, config.ProviderOllama)

	def := config.ProviderDefaults[provider]
	switch provider {
	case config.ProviderOllama:
		return openaicompat.New(cmp.Or(ai.BaseURL, def.BaseURL), cmp.Or(ai.Model, def.Model), ai.APIKey), nil
	case config.ProviderOpenAI:
		if ai.Model == "" || ai.APIKey == "" {
			return nil, fmt.Errorf("provider %q needs a model and an API key", provider)
		}

		return openaicompat.New(cmp.Or(ai.BaseURL, def.BaseURL), ai.Model, ai.APIKey), nil
	case config.ProviderOpenAICompatible:
		if ai.BaseURL == "" || ai.Model == "" {
			return nil, fmt.Errorf("provider %q needs a base URL and a model", provider)
		}

		return openaicompat.New(ai.BaseURL, ai.Model, ai.APIKey), nil
	case config.ProviderAnthropic:
		if ai.APIKey == "" {
			return nil, fmt.Errorf("provider %q needs an API key", provider)
		}

		return anthropic.New(ai.APIKey, cmp.Or(ai.Model, def.Model)), nil
	}

	return nil, fmt.Errorf("unknown AI provider %q (use ollama, openai, openai-compatible or anthropic)", ai.Provider)
}
