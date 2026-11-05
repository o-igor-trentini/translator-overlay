package bootstrap

import (
	"cmp"
	"errors"
	"fmt"
	"os"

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
			return nil, errors.New(`provider "openai" needs ai.model and ai.apiKey`)
		}
		return openaicompat.New(cmp.Or(ai.BaseURL, "https://api.openai.com/v1"), ai.Model, ai.APIKey), nil
	case "openai-compatible":
		if ai.BaseURL == "" || ai.Model == "" {
			return nil, errors.New(`provider "openai-compatible" needs ai.baseURL and ai.model`)
		}
		return openaicompat.New(ai.BaseURL, ai.Model, ai.APIKey), nil
	case "anthropic":
		key := cmp.Or(os.Getenv("ANTHROPIC_API_KEY"), ai.APIKey)
		if key == "" {
			return nil, errors.New(`provider "anthropic" needs ai.apiKey or ANTHROPIC_API_KEY`)
		}
		return anthropic.New(key, cmp.Or(ai.Model, "claude-haiku-5-5")), nil
	}
	return nil, fmt.Errorf("unknown ai.provider %q (use ollama, openai, openai-compatible or anthropic)", ai.Provider)
}
