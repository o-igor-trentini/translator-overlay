// Package dictionaryapi implements lookup.Dictionary with dictionaryapi.dev (English only).
package dictionaryapi

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"

	"translator-overlay/internal/lookup"
)

type Client struct {
	BaseURL string
}

func New() Client {
	return Client{BaseURL: "https://api.dictionaryapi.dev/api/v2/entries/en/"}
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

func (c Client) Lookup(ctx context.Context, word string) ([]lookup.Entry, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+url.PathEscape(word), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, nil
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
