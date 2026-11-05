// Package dictionaryapi implements lookup.Dictionary with dictionaryapi.dev (English only).
package dictionaryapi

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"translator-overlay/internal/lookup"
)

type Client struct {
	BaseURL    string
	RetryDelay time.Duration
}

func New() Client {
	return Client{BaseURL: "https://api.dictionaryapi.dev/api/v2/entries/en/", RetryDelay: 500 * time.Millisecond}
}

// wireEntry is the subset of the API response we read.
type wireEntry struct {
	Word      string `json:"word"`
	Phonetic  string `json:"phonetic"`
	Phonetics []struct {
		Text string `json:"text"`
	} `json:"phonetics"`
	Meanings []lookup.Meaning `json:"meanings"`
}

func (c Client) Lookup(ctx context.Context, log *slog.Logger, word string) ([]lookup.Entry, error) {
	resp, err := c.get(ctx, word)
	// O dictionaryapi.dev devolve 502 de vez em quando e acerta na tentativa seguinte.
	if err == nil && resp.StatusCode >= http.StatusInternalServerError {
		log.Warn("dictionary retrying", "status", resp.StatusCode)
		resp.Body.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(c.RetryDelay):
		}
		resp, err = c.get(ctx, word)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("dictionary: %w: %w", lookup.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("dictionary: %w", lookup.ErrRateLimited)
	case resp.StatusCode >= http.StatusInternalServerError:
		return nil, fmt.Errorf("dictionary: %w: %s", lookup.ErrUnavailable, resp.Status)
	default:
		return nil, fmt.Errorf("dictionary: %s", resp.Status)
	}
	var wire []wireEntry
	if err := json.UnmarshalRead(resp.Body, &wire); err != nil {
		return nil, fmt.Errorf("dictionary: %w", err)
	}
	entries := make([]lookup.Entry, 0, len(wire))
	for _, w := range wire {
		// Some entries leave Phonetic empty and only fill the phonetics list.
		phonetic := w.Phonetic
		for _, p := range w.Phonetics {
			phonetic = cmp.Or(phonetic, p.Text)
		}
		entries = append(entries, lookup.Entry{Word: w.Word, Phonetic: phonetic, Meanings: w.Meanings})
	}
	return entries, nil
}

func (c Client) get(ctx context.Context, word string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+url.PathEscape(word), nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}
