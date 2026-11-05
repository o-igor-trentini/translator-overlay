package lookup

import (
	"errors"
	"testing"
)

func TestExplain(t *testing.T) {
	if systemPrompt("pt", true) == systemPrompt("pt", false) {
		t.Fatal("short and long prompts are the same")
	}
	err := Service{}.Explain(t.Context(), "word", "pt", "long", func(string) {})
	if !errors.Is(err, ErrNoLLM) {
		t.Fatalf("nil LLM: got %v", err)
	}
}
