// Package openaicompat implements lookup.LLM for any server speaking the OpenAI
// chat completions protocol: Ollama, LM Studio, llama.cpp server, OpenAI itself.
package openaicompat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"translator-overlay/internal/lookup"
)

type Client struct {
	baseURL string
	model   string
	apiKey  string // optional; local servers don't need one
}

func New(baseURL, model, apiKey string) *Client {
	return &Client{baseURL: strings.TrimSuffix(baseURL, "/"), model: model, apiKey: apiKey}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// Stream has no timeout of its own: a local server may take a while to load
// the model on the first request. Cancel ctx to stop it.
func (c *Client) Stream(ctx context.Context, log *slog.Logger, system, user string, onText func(string)) error {
	log = log.WithGroup("openaicompat").With("model", c.model)
	start := time.Now()
	log.Debug("stream started")
	defer func() { log.Debug("stream ended", "duration", time.Since(start)) }()
	body, err := json.Marshal(struct {
		Model    string    `json:"model"`
		Stream   bool      `json:"stream"`
		Messages []message `json:"messages"`
	}{c.model, true, []message{{"system", system}, {"user", user}}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("can't reach %s, is the server running? (Ollama: `ollama serve`): %w: %w", c.baseURL, lookup.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		kind := statusKind(resp.StatusCode)
		if resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("model %q not found at %s (Ollama: `ollama pull %s`): %w: %s", c.model, c.baseURL, c.model, kind, bytes.TrimSpace(msg))
		}
		if kind == nil {
			return fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(msg))
		}
		return fmt.Errorf("%s: %w: %s", resp.Status, kind, bytes.TrimSpace(msg))
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue // blank separators, comments, other SSE fields
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			return nil
		}
		var ch chunk
		if err := json.Unmarshal([]byte(data), &ch); err != nil {
			return fmt.Errorf("bad stream chunk: %w", err)
		}
		if len(ch.Choices) > 0 && ch.Choices[0].Delta.Content != "" {
			onText(ch.Choices[0].Delta.Content)
		}
	}
	return sc.Err()
}

// statusKind maps an HTTP status to a lookup error kind, nil when none fits.
func statusKind(code int) error {
	switch {
	case code == http.StatusNotFound:
		return lookup.ErrModelNotFound
	case code == http.StatusUnauthorized, code == http.StatusForbidden:
		return lookup.ErrAuth
	case code == http.StatusTooManyRequests:
		return lookup.ErrRateLimited
	case code >= http.StatusInternalServerError:
		return lookup.ErrUnavailable
	}
	return nil
}
