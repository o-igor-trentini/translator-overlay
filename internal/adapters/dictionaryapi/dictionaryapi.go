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

	"translator-overlay/internal/adapters/httpstatus"
	"translator-overlay/internal/lookup"
)

type Client struct {
	BaseURL    string
	RetryDelay time.Duration
	// Timeout vale para a busca inteira, retry incluído; zero usa defaultTimeout.
	Timeout time.Duration
}

// A UI só mostra a busca quando o dicionário e a IA terminam: sem limite, um
// servidor travado deixaria o overlay carregando para sempre.
const defaultTimeout = 5 * time.Second

func New() Client {
	return Client{BaseURL: "https://api.dictionaryapi.dev/api/v2/entries/en/", RetryDelay: 500 * time.Millisecond}
}

// wireEntry is the subset of the API response we read.
type wireEntry struct {
	Word      string `json:"word"`
	Phonetic  string `json:"phonetic"`
	Phonetics []struct {
		Text  string `json:"text"`
		Audio string `json:"audio"`
	} `json:"phonetics"`
	Meanings []lookup.Meaning `json:"meanings"`
}

func (c Client) Lookup(ctx context.Context, log *slog.Logger, word string) ([]lookup.Entry, error) {
	reqCtx, cancel := context.WithTimeout(ctx, cmp.Or(c.Timeout, defaultTimeout))
	defer cancel()

	resp, err := c.get(reqCtx, word)
	// O dictionaryapi.dev devolve 502 de vez em quando e acerta na tentativa seguinte.
	if err == nil && resp.StatusCode >= http.StatusInternalServerError {
		log.Warn("dictionary retrying", "status", resp.StatusCode)
		resp.Body.Close()

		select {
		case <-reqCtx.Done():
			err = reqCtx.Err()
		case <-time.After(c.RetryDelay):
			resp, err = c.get(reqCtx, word)
		}
	}

	// Só o cancelamento de quem chamou volta como ctx.Err(); o timeout é falha do serviço.
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, fmt.Errorf("dictionary: %w: %w", lookup.ErrUnavailable, err)
	}

	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, nil
	default:
		if kind := httpstatus.Kind(resp.StatusCode); kind != nil {
			return nil, fmt.Errorf("dictionary: %w: %s", kind, resp.Status)
		}

		return nil, fmt.Errorf("dictionary: %s", resp.Status)
	}

	var wire []wireEntry
	if err := json.UnmarshalRead(resp.Body, &wire); err != nil {
		return nil, fmt.Errorf("dictionary: %w", err)
	}

	entries := make([]lookup.Entry, 0, len(wire))
	for _, w := range wire {
		// Some entries leave Phonetic empty and only fill the phonetics list.
		// O áudio também mora só na lista, e nem todo item tem um.
		phonetic, audio := w.Phonetic, ""
		for _, p := range w.Phonetics {
			phonetic, audio = cmp.Or(phonetic, p.Text), cmp.Or(audio, p.Audio)
		}

		entries = append(entries, lookup.Entry{Word: w.Word, Phonetic: phonetic, Audio: audio, Meanings: w.Meanings})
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
