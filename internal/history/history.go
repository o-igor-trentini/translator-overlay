// Package history guarda as últimas palavras buscadas com o resultado do
// dicionário e as explicações geradas, para servir de cache e de lista na UI.
package history

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"translator-overlay/internal/jsonfile"
	"translator-overlay/internal/lookup"
)

type Entry struct {
	Word    string            `json:"word"`              // como foi digitada na última busca
	Dict    []lookup.Entry    `json:"dict,omitempty"`    // só resultado encontrado
	Explain map[string]string `json:"explain,omitempty"` // ExplainKey → texto
	// DictTr guarda, por idioma, as definições de lookup.Senses(Dict) traduzidas pela IA.
	DictTr map[lookup.Lang][]string `json:"dictTr,omitempty"`
}

// Store mantém tudo na memória e regrava o arquivo inteiro a cada mudança:
// com no máximo 50 entradas, isso custa menos que qualquer banco.
type Store struct {
	mu      sync.Mutex
	path    string
	limit   int
	entries []Entry // [0] é a mais recente
}

// ExplainKey identifica uma versão da explicação: o mesmo texto não serve
// para outro prompt, idioma ou tamanho.
func ExplainKey(prompt string, lang lookup.Lang, length lookup.Length) string {
	return prompt + "/" + string(lang) + "/" + string(length)
}

// Load devolve um Store vazio quando o arquivo não existe. Arquivo corrompido
// também dá um Store vazio e utilizável, junto com o erro.
func Load(path string, limit int) (*Store, error) {
	s := &Store{path: path, limit: limit}
	if err := jsonfile.Read(path, &s.entries); err != nil {
		s.entries = nil
		return s, err
	}

	s.trim()

	return s, nil
}

func (s *Store) index(word string) int {
	key := strings.ToLower(word)
	for i, e := range s.entries {
		if strings.ToLower(e.Word) == key {
			return i
		}
	}

	return -1
}

// Get devolve uma cópia rasa; não altere Dict, Explain nem DictTr.
func (s *Store) Get(word string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if i := s.index(word); i >= 0 {
		return s.entries[i], true
	}

	return Entry{}, false
}

// Update cria a entrada se faltar, leva para o topo, aplica fn e grava.
func (s *Store) Update(word string, fn func(*Entry)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	e := Entry{}
	if i := s.index(word); i >= 0 {
		e = s.entries[i]
		s.entries = slices.Delete(s.entries, i, i+1)
	}

	e.Word = word
	// Mapa novo: quem recebeu uma cópia por Get não vê a mudança no meio da leitura.
	e.Explain = maps.Clone(e.Explain)
	if e.Explain == nil {
		e.Explain = map[string]string{}
	}

	e.DictTr = maps.Clone(e.DictTr)
	if e.DictTr == nil {
		e.DictTr = map[lookup.Lang][]string{}
	}

	if fn != nil {
		fn(&e)
	}

	s.entries = slices.Insert(s.entries, 0, e)
	s.trim()

	return s.save()
}

func (s *Store) Words() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	words := make([]string, len(s.entries))
	for i, e := range s.entries {
		words[i] = e.Word
	}

	return words
}

func (s *Store) SetLimit(n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.limit = n
	s.trim()

	return s.save()
}

// Remove tira a palavra, se estiver na lista, e grava.
func (s *Store) Remove(word string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	i := s.index(word)
	if i < 0 {
		return nil
	}

	s.entries = slices.Delete(s.entries, i, i+1)

	return s.save()
}

func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.entries = nil

	return s.save()
}

func (s *Store) trim() {
	if len(s.entries) > s.limit {
		s.entries = s.entries[:s.limit]
	}
}

func (s *Store) save() error { return jsonfile.Write(s.path, s.entries) }
