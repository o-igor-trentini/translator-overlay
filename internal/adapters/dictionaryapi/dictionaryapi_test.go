package dictionaryapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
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

	entries, err := c.Lookup(t.Context(), "bloke")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Phonetic != "/bləʊk/" {
		t.Fatalf("entries = %+v", entries)
	}
	m := entries[0].Meanings[0]
	if m.PartOfSpeech != "noun" || m.Definitions[0].Example != "He's a nice bloke." || m.Synonyms[0] != "guy" {
		t.Fatalf("meaning = %+v", m)
	}

	entries, err = c.Lookup(t.Context(), "zzzz")
	if err != nil || entries != nil {
		t.Fatalf("not found: entries=%v err=%v", entries, err)
	}
}
