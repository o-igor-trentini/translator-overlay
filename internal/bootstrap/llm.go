package bootstrap

import (
	"cmp"
	"errors"
	"fmt"

	"translator-overlay/internal/adapters/anthropic"
	"translator-overlay/internal/adapters/openaicompat"
	"translator-overlay/internal/config"
	"translator-overlay/internal/lookup"
)

// NewLLM maps config "ai.provider" to the adapter behind the lookup.LLM port.
func NewLLM(ai config.AI) (lookup.LLM, error) {
	switch ai.Provider {
	case "", "ollama":
		return openaicompat.New(cmp.Or(ai.BaseURL, "http://localhost:11434/v1"), cmp.Or(ai.Model, "gemma3:4b"), ai.APIKey), nil
	case "openai":
		if ai.Model == "" || ai.APIKey == "" {
			return nil, errors.New(`provider "openai" needs a model and an API key`)
		}
		return openaicompat.New(cmp.Or(ai.BaseURL, "https://api.openai.com/v1"), ai.Model, ai.APIKey), nil
	case "openai-compatible":
		if ai.BaseURL == "" || ai.Model == "" {
			return nil, errors.New(`provider "openai-compatible" needs a base URL and a model`)
		}
		return openaicompat.New(ai.BaseURL, ai.Model, ai.APIKey), nil
	case "anthropic":
		if ai.APIKey == "" {
			return nil, errors.New(`provider "anthropic" needs an API key`)
		}
		return anthropic.New(ai.APIKey, cmp.Or(ai.Model, "claude-haiku-5-5")), nil
	}
	return nil, fmt.Errorf("unknown AI provider %q (use ollama, openai, openai-compatible or anthropic)", ai.Provider)
}
