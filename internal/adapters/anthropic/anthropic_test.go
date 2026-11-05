package anthropic

import (
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/lookup"
)

var discard = slog.New(slog.DiscardHandler)

// sse monta a resposta em streaming da Messages API.
func sse(events ...string) string {
	var b strings.Builder

	for _, e := range events {
		var v struct {
			Type string `json:"type"`
		}

		_ = json.Unmarshal([]byte(e), &v)
		b.WriteString("event: " + v.Type + "\ndata: " + e + "\n\n")
	}

	return b.String()
}

// newClient aponta para srv e não repete pedidos: o retry do SDK atrasaria os casos de erro.
func newClient(srv *httptest.Server) *Client {
	return New("k", "claude-haiku-5-5", option.WithBaseURL(srv.URL), option.WithMaxRetries(0))
}

func TestStream(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/messages", r.URL.Path)
		assert.Equal(t, "Bearer k", r.Header.Get("Authorization"))

		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
			System []struct {
				Text string `json:"text"`
			} `json:"system"`
		}

		b, _ := io.ReadAll(r.Body)
		if assert.NoError(t, json.Unmarshal(b, &req)) {
			assert.Equal(t, "claude-haiku-5-5", req.Model)
			assert.True(t, req.Stream)
			assert.Equal(t, "sys", req.System[0].Text)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(
			`{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"claude-haiku-5-5","content":[],"usage":{"input_tokens":1,"output_tokens":0}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`,
			`{"type":"message_stop"}`,
		))
	}))
	defer srv.Close()

	var got strings.Builder

	err := newClient(srv).Stream(t.Context(), discard, "sys", "bloke", func(s string) { got.WriteString(s) })
	require.NoError(t, err)
	assert.Equal(t, "Hello", got.String())
}

func TestStreamErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int // 0: servidor fora do ar
		kind   error
	}{
		{name: "401 is an auth error", status: http.StatusUnauthorized, kind: lookup.ErrAuth},
		{name: "404 is model not found", status: http.StatusNotFound, kind: lookup.ErrModelNotFound},
		{name: "429 is rate limited", status: http.StatusTooManyRequests, kind: lookup.ErrRateLimited},
		{name: "500 is unavailable", status: http.StatusInternalServerError, kind: lookup.ErrUnavailable},
		{name: "no server is unavailable", kind: lookup.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				io.WriteString(w, `{"type":"error","error":{"type":"x","message":"nope"}}`)
			}))
			if tt.status == 0 {
				srv.Close()
			} else {
				defer srv.Close()
			}

			err := newClient(srv).Stream(t.Context(), discard, "s", "u", func(string) {})
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.kind)
			assert.Contains(t, err.Error(), "anthropic:")
		})
	}
}

// Busca cancelada pelo usuário volta sem erro de integração: a UI não mostra aviso.
func TestStreamCanceled(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := newClient(srv).Stream(ctx, discard, "s", "u", func(string) {})
	assert.NotErrorIs(t, err, lookup.ErrUnavailable)
}
