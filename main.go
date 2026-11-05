// Composition root: reads the config, picks the adapters and starts the UI.
package main

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"log"
	"os"

	"translator-overlay/internal/adapters/anthropic"
	"translator-overlay/internal/adapters/dictionaryapi"
	"translator-overlay/internal/adapters/mediakey"
	"translator-overlay/internal/adapters/openaicompat"
	"translator-overlay/internal/config"
	"translator-overlay/internal/lookup"
	"translator-overlay/internal/ui"
)

//go:embed all:frontend
var assets embed.FS

// newLLM maps config "ai.provider" to an adapter.
func newLLM(ai config.AI) (lookup.LLM, error) {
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

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	llm, err := newLLM(cfg.AI)
	if err != nil {
		p, _ := config.Path()
		log.Fatalf("%s: %v", p, err)
	}
	// Cmd+Shift+Space triggers Siri on macOS 27, so the default avoids it.
	shortcut := cmp.Or(os.Getenv("OVERLAY_SHORTCUT"), cfg.Shortcut, "Option+Space")

	svc := lookup.Service{Dict: dictionaryapi.New(), LLM: llm}
	if err := ui.Run(assets, svc, mediakey.New(), cfg, shortcut); err != nil {
		log.Fatal(err)
	}
}
