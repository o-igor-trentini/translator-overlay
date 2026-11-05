// Package anthropic implements lookup.LLM with the Claude API.
package anthropic

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"translator-overlay/internal/lookup"
)

type Client struct {
	client sdk.Client
	model  string
}

func New(apiKey, model string) *Client {
	return &Client{client: sdk.NewClient(option.WithAPIKey(apiKey)), model: model}
}

func (c *Client) Stream(ctx context.Context, log *slog.Logger, system, user string, onText func(string)) error {
	log = log.WithGroup("anthropic").With("model", c.model)
	start := time.Now()
	log.Debug("stream started")
	defer func() { log.Debug("stream ended", "duration", time.Since(start)) }()
	stream := c.client.Messages.NewStreaming(ctx, sdk.MessageNewParams{
		Model:        c.model,
		MaxTokens:    4096,
		OutputConfig: sdk.OutputConfigParam{Effort: sdk.OutputConfigEffortLow}, // a lookup needs speed, not depth
		System:       []sdk.TextBlockParam{{Text: system}},
		Messages:     []sdk.MessageParam{sdk.NewUserMessage(sdk.NewTextBlock(user))},
	})
	defer stream.Close()
	for stream.Next() {
		if e, ok := stream.Current().AsAny().(sdk.ContentBlockDeltaEvent); ok {
			if d, ok := e.Delta.AsAny().(sdk.TextDelta); ok {
				onText(d.Text)
			}
		}
	}
	err := stream.Err()
	if err == nil || ctx.Err() != nil {
		return err
	}
	apiErr, ok := errors.AsType[*sdk.Error](err)
	switch {
	case !ok:
		return fmt.Errorf("anthropic: %w: %w", lookup.ErrUnavailable, err) // rede, DNS, timeout
	case apiErr.StatusCode == http.StatusUnauthorized, apiErr.StatusCode == http.StatusForbidden:
		return fmt.Errorf("anthropic: %w: %w", lookup.ErrAuth, err)
	case apiErr.StatusCode == http.StatusNotFound:
		return fmt.Errorf("anthropic: %w: %w", lookup.ErrModelNotFound, err)
	case apiErr.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("anthropic: %w: %w", lookup.ErrRateLimited, err)
	case apiErr.StatusCode >= http.StatusInternalServerError: // inclui 529, API sobrecarregada
		return fmt.Errorf("anthropic: %w: %w", lookup.ErrUnavailable, err)
	}
	return err
}
