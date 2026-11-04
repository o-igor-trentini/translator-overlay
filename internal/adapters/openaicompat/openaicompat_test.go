package openaicompat

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("path=%s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		var req struct {
			Model    string    `json:"model"`
			Stream   bool      `json:"stream"`
			Messages []message `json:"messages"`
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &req); err != nil || req.Model != "gemma3:4b" || !req.Stream || req.Messages[1].Content != "bloke" {
			t.Errorf("req=%+v err=%v", req, err)
		}
		io.WriteString(w, ": keep-alive\n\n"+
			`data: {"choices":[{"delta":{"role":"assistant"}}]}`+"\n\n"+
			`data: {"choices":[{"delta":{"content":"Hel"}}]}`+"\n\n"+
			`data: {"choices":[{"delta":{"content":"lo"}}]}`+"\n\n"+
			"data: [DONE]\n\n"+
			`data: {"choices":[{"delta":{"content":"ignored"}}]}`+"\n\n")
	}))
	defer srv.Close()

	var got strings.Builder
	err := New(srv.URL+"/v1/", "gemma3:4b", "k").Stream(t.Context(), "sys", "bloke", func(s string) { got.WriteString(s) })
	if err != nil || got.String() != "Hello" {
		t.Fatalf("got %q, err %v", got.String(), err)
	}
}

func TestStreamErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"model \"nope\" not found, try pulling it first"}}`, http.StatusNotFound)
	}))
	err := New(srv.URL, "nope", "").Stream(t.Context(), "s", "u", func(string) {})
	if err == nil || !strings.Contains(err.Error(), "ollama pull nope") {
		t.Fatalf("404: %v", err)
	}

	srv.Close() // nothing listening any more
	err = New(srv.URL, "m", "").Stream(t.Context(), "s", "u", func(string) {})
	if err == nil || !strings.Contains(err.Error(), "is the server running?") {
		t.Fatalf("refused: %v", err)
	}
}
