package bootstrap

import (
	"fmt"
	"testing"

	"translator-overlay/internal/adapters/anthropic"
	"translator-overlay/internal/adapters/openaicompat"
	"translator-overlay/internal/config"
)

func TestNewLLM(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	ok := []struct {
		ai   config.AI
		want any
	}{
		{config.AI{}, &openaicompat.Client{}}, // zero config: local Ollama
		{config.AI{Provider: "openai", Model: "m", APIKey: "k"}, &openaicompat.Client{}},
		{config.AI{Provider: "openai-compatible", BaseURL: "http://x/v1", Model: "m"}, &openaicompat.Client{}},
		{config.AI{Provider: "anthropic", APIKey: "k"}, &anthropic.Client{}},
	}
	for _, tc := range ok {
		llm, err := NewLLM(tc.ai)
		if err != nil {
			t.Fatalf("%+v: %v", tc.ai, err)
		}
		if got, want := typeName(llm), typeName(tc.want); got != want {
			t.Fatalf("%+v: got %s, want %s", tc.ai, got, want)
		}
	}

	for _, ai := range []config.AI{
		{Provider: "openai", Model: "m"},            // no key
		{Provider: "openai-compatible", Model: "m"}, // no baseURL
		{Provider: "anthropic"},                     // no key
		{Provider: "gemini"},                        // unknown
	} {
		if _, err := NewLLM(ai); err == nil {
			t.Fatalf("%+v: want error", ai)
		}
	}
}

func typeName(v any) string { return fmt.Sprintf("%T", v) }
