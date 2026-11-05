package openaicompat

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer k", r.Header.Get("Authorization"))
		var req struct {
			Model    string    `json:"model"`
			Stream   bool      `json:"stream"`
			Messages []message `json:"messages"`
		}
		b, _ := io.ReadAll(r.Body)
		if assert.NoError(t, json.Unmarshal(b, &req)) {
			assert.Equal(t, "gemma3:4b", req.Model)
			assert.True(t, req.Stream)
			assert.Equal(t, "bloke", req.Messages[1].Content)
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
	require.NoError(t, err)
	assert.Equal(t, "Hello", got.String())
}

func TestStreamErrors(t *testing.T) {
	tests := []struct {
		name    string
		model   string
		baseURL func(t *testing.T) string
		wantErr string
	}{
		{
			name:  "model not found suggests ollama pull",
			model: "nope",
			baseURL: func(t *testing.T) string {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					http.Error(w, `{"error":{"message":"model \"nope\" not found, try pulling it first"}}`, http.StatusNotFound)
				}))
				t.Cleanup(srv.Close)
				return srv.URL
			},
			wantErr: "ollama pull nope",
		},
		{
			name:  "connection refused asks if the server runs",
			model: "m",
			baseURL: func(t *testing.T) string {
				srv := httptest.NewServer(http.NotFoundHandler())
				srv.Close() // nothing listening any more
				return srv.URL
			},
			wantErr: "is the server running?",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := New(tt.baseURL(t), tt.model, "").Stream(t.Context(), "s", "u", func(string) {})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}
