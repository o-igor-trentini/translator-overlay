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

	"translator-overlay/internal/adapters/httpstatus"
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

	resp, err := c.post(ctx, struct {
		Model    string    `json:"model"`
		Stream   bool      `json:"stream"`
		Messages []message `json:"messages"`
	}{c.model, true, []message{{"system", system}, {"user", user}}})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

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

// Warm carrega o modelo na memória pedindo um único token, para a primeira
// busca não esperar a carga (alguns segundos no Ollama).
func (c *Client) Warm(ctx context.Context) error {
	resp, err := c.post(ctx, struct {
		Model     string    `json:"model"`
		MaxTokens int       `json:"max_tokens"`
		Messages  []message `json:"messages"`
	}{c.model, 1, []message{{"user", "hi"}}})
	if err != nil {
		return err
	}

	return resp.Body.Close()
}

// post manda payload ao /chat/completions e só devolve a resposta com status 200.
func (c *Client) post(ctx context.Context, payload any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")

	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, fmt.Errorf("can't reach %s, is the server running? (Ollama: `ollama serve`): %w: %w", c.baseURL, lookup.ErrUnavailable, err)
	}

	if resp.StatusCode == http.StatusOK {
		return resp, nil
	}

	defer resp.Body.Close()

	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))

	kind := httpstatus.Kind(resp.StatusCode)
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("model %q not found at %s (Ollama: `ollama pull %s`): %w: %s", c.model, c.baseURL, c.model, kind, bytes.TrimSpace(msg))
	}

	if kind == nil {
		return nil, fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(msg))
	}

	return nil, fmt.Errorf("%s: %w: %s", resp.Status, kind, bytes.TrimSpace(msg))
}
