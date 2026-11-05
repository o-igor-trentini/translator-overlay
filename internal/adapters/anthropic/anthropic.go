// Package anthropic implements lookup.LLM with the Claude API.
package anthropic

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"translator-overlay/internal/adapters/httpstatus"
	"translator-overlay/internal/lookup"
)

type Client struct {
	client sdk.Client
	model  string
}

// opts vão para o SDK depois da chave; os testes usam option.WithBaseURL.
func New(apiKey, model string, opts ...option.RequestOption) *Client {
	return &Client{client: sdk.NewClient(append([]option.RequestOption{option.WithAPIKey(apiKey)}, opts...)...), model: model}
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

	kind := lookup.ErrUnavailable // sem resposta da API: rede, DNS, timeout
	if apiErr, ok := errors.AsType[*sdk.Error](err); ok {
		kind = httpstatus.Kind(apiErr.StatusCode)
	}

	if kind == nil {
		return err
	}

	return fmt.Errorf("anthropic: %w: %w", kind, err)
}
