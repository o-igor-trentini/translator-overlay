package dictionaryapi

import (
	"bytes"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/lookup"
)

func TestLookup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bloke" {
			http.NotFound(w, r)
			return
		}

		w.Write([]byte(`[{"word":"bloke","phonetic":"","phonetics":[{"audio":"x.mp3"},{"text":"/bləʊk/"}],"license":{"name":"x"},
			"meanings":[{"partOfSpeech":"noun","definitions":[{"definition":"A man, a fellow.","example":"He's a nice bloke."}],"synonyms":["guy"]}]}]`))
	}))
	defer srv.Close()

	c := Client{BaseURL: srv.URL + "/"}

	tests := []struct {
		name string
		word string
		want []lookup.Entry
	}{
		{
			name: "found, phonetic and audio taken from phonetics",
			word: "bloke",
			want: []lookup.Entry{{
				Word:     "bloke",
				Phonetic: "/bləʊk/",
				Audio:    "x.mp3",
				Meanings: []lookup.Meaning{{
					PartOfSpeech: "noun",
					Definitions:  []lookup.Definition{{Definition: "A man, a fellow.", Example: "He's a nice bloke."}},
					Synonyms:     []string{"guy"},
				}},
			}},
		},
		{name: "not found is nil without error", word: "zzzz", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := c.Lookup(t.Context(), discard, tt.word)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLookupErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		statuses  []int // resposta de cada tentativa, em ordem
		wantErr   error
		wantCalls int32
	}{
		{name: "502 then 200 retries once", statuses: []int{http.StatusBadGateway, http.StatusOK}, wantCalls: 2},
		{name: "502 twice gives up", statuses: []int{http.StatusBadGateway, http.StatusBadGateway}, wantErr: lookup.ErrUnavailable, wantCalls: 2},
		{name: "429 does not retry", statuses: []int{http.StatusTooManyRequests}, wantErr: lookup.ErrRateLimited, wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statuses[calls.Add(1)-1])
				w.Write([]byte(`[]`))
			}))
			defer srv.Close()

			_, err := Client{BaseURL: srv.URL + "/"}.Lookup(t.Context(), discard, "word")
			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, tt.wantErr)
			}

			assert.Equal(t, tt.wantCalls, calls.Load())
		})
	}
}

var discard = slog.New(slog.DiscardHandler)

func TestLookupRetryLogs(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
		}

		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	var buf bytes.Buffer

	log := slog.New(slog.NewJSONHandler(&buf, nil)).With("trace_id", "t1")
	_, err := Client{BaseURL: srv.URL + "/"}.Lookup(t.Context(), log, "word")
	require.NoError(t, err)

	var rec map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &rec))
	assert.Equal(t, "dictionary retrying", rec["msg"])
	assert.Equal(t, "WARN", rec["level"])
	assert.InDelta(t, http.StatusBadGateway, rec["status"], 0)
	assert.Equal(t, "t1", rec["trace_id"])
}

func TestLookupTimeout(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // servidor travado
	}))
	defer srv.Close()

	_, err := Client{BaseURL: srv.URL + "/", Timeout: 50 * time.Millisecond}.Lookup(t.Context(), discard, "word")
	assert.ErrorIs(t, err, lookup.ErrUnavailable)
}

func TestLookupUnreachable(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // nada mais escutando

	_, err := Client{BaseURL: srv.URL + "/"}.Lookup(t.Context(), discard, "word")
	assert.ErrorIs(t, err, lookup.ErrUnavailable)
}
