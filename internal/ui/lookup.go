package ui

// Fluxo de uma busca: dicionário e explicação em paralelo, com o histórico como cache.

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"translator-overlay/internal/config"
	"translator-overlay/internal/history"
	"translator-overlay/internal/lookup"
)

type LookupRequest struct {
	ID   int         `json:"id"`
	Word string      `json:"word"`
	Lang lookup.Lang `json:"lang"`
	// Fresh pede uma explicação nova no lugar da que está no histórico.
	Fresh bool `json:"fresh,omitempty"`
}

// DictResult pode chegar duas vezes para o mesmo ID: em inglês e, depois, com
// as definições traduzidas.
type DictResult struct {
	ID       int            `json:"id"`
	Word     string         `json:"word,omitempty"`
	Phonetic string         `json:"phonetic,omitempty"`
	Audio    string         `json:"audio,omitempty"`
	Senses   []lookup.Sense `json:"senses"`
	Error    string         `json:"error,omitempty"` // código, traduzido pelo frontend
}

type ExplainChunk struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

type ExplainEnd struct {
	ID    int    `json:"id"`
	Error string `json:"error,omitempty"` // código, traduzido pelo frontend
	// NotEnglish: a IA disse que a busca não é inglês, e o frontend mostra só um
	// aviso. Language é o idioma que ela parece ter, escrito pela IA (pode faltar).
	NotEnglish bool   `json:"notEnglish,omitempty"`
	Language   string `json:"language,omitempty"`
}

// warmer é opcional no LLM: o adapter que sabe carregar o modelo antes da busca.
type warmer interface {
	Warm(ctx context.Context) error
}

func (o *overlay) lookup(req LookupRequest) {
	word := strings.TrimSpace(req.Word)
	if word == "" {
		return
	}

	o.mu.Lock()
	if o.cancel != nil {
		o.cancel()
	}

	ctx, cancel := context.WithCancel(context.Background())
	o.cancel = cancel
	svc, cfg := o.svc, o.cfg
	o.mu.Unlock()

	log := o.log.With("trace_id", newTraceID(), "req_id", req.ID, "word", word)

	cached, ok := o.history.Get(word)
	if !ok {
		cached, _ = o.vocab.Get(word)
	}

	lang := lookup.NormalizeLang(req.Lang)
	phrase := lookup.IsPhrase(word)

	version := lookup.PromptVersion
	if phrase {
		version = lookup.PhrasePromptVersion
	}

	key := history.ExplainKey(version, lang, cfg.ExplainLength)
	// Toda busca entra no topo da lista, mesmo antes (ou sem) resultado para guardar.
	o.saveHistory(log, word, nil)

	var (
		wg         sync.WaitGroup
		notEnglish atomic.Bool
	)
	// O dicionário não tem frases: elas ficam só com a IA.
	if cfg.Dictionary && !phrase {
		// A IA só traduz quando a explicação está ligada: desligada, ela pode nem estar rodando.
		translate := cfg.AIEnabled && svc.LLM != nil && lang != lookup.LangEN

		wg.Go(func() { o.define(ctx, log.With("op", "define"), svc, req.ID, word, lang, translate, cached) })
	}

	if cfg.AIEnabled {
		text := cached.Explain[key]
		if req.Fresh {
			text = ""
		}

		wg.Go(func() {
			notEnglish.Store(o.explain(ctx, log.With("op", "explain", "provider", cfg.AI.Provider), svc, req, word, cfg.ExplainLength, key, text))
		})
	}

	// Remove só depois das duas: o define (ou a tradução) ainda pode gravar a
	// palavra no histórico e trazê-la de volta.
	go func() {
		wg.Wait()

		if !notEnglish.Load() {
			return
		}

		if err := o.history.Remove(word); err != nil {
			log.Warn("remove from history failed", "err", err)
		}
	}()
}

// warm carrega o modelo enquanto o usuário digita. Só no Ollama: num
// fornecedor pago, cada abertura do overlay custaria uma chamada.
func (o *overlay) warm() {
	o.mu.Lock()
	llm, cfg := o.svc.LLM, o.cfg
	o.mu.Unlock()

	w, ok := llm.(warmer)
	if !ok || !cfg.AIEnabled || cfg.AI.Provider != config.ProviderOllama {
		return
	}

	go func() {
		start := time.Now()

		if err := w.Warm(context.Background()); err != nil {
			o.log.Debug("warm failed", "err", err)
			return
		}

		o.log.Debug("model warmed", "duration", time.Since(start))
	}()
}

// cancelLookup para a busca em andamento quando o overlay fecha: ninguém vê o
// resultado, e o Ollama deixa de disputar a GPU com o vídeo.
func (o *overlay) cancelLookup() {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.cancel != nil {
		o.cancel()
		o.cancel = nil
	}
}

func (o *overlay) saveHistory(log *slog.Logger, word string, fn func(*history.Entry)) {
	if err := o.history.Update(word, fn); err != nil {
		log.Warn("save history failed", "err", err)
	}
}

// define usa o que já está no histórico (cached) e, com translate, troca as
// definições pela tradução em lang depois de mostrá-las em inglês.
func (o *overlay) define(ctx context.Context, log *slog.Logger, svc lookup.Service, id int, word string, lang lookup.Lang, translate bool, cached history.Entry) {
	entries := cached.Dict
	if entries != nil {
		log.Debug("cache hit")
	} else {
		var err error

		entries, err = svc.Define(ctx, log, word)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("lookup failed", "err", err)
				o.emit(evDictResult, DictResult{ID: id, Error: friendly(err, dictCodes)})
			}

			return
		}

		if len(entries) > 0 {
			o.saveHistory(log, word, func(e *history.Entry) { e.Dict = entries })
		}
	}

	res := DictResult{ID: id}
	if len(entries) > 0 {
		res.Word, res.Phonetic, res.Audio = entries[0].Word, entries[0].Phonetic, entries[0].Audio
	}

	senses := lookup.Senses(entries)
	for i := range senses {
		senses[i].PartOfSpeech = lookup.PartOfSpeech(senses[i].PartOfSpeech, lang)
	}

	res.Senses = senses
	if !translate || len(senses) == 0 {
		o.emit(evDictResult, res)
		return
	}

	// Tradução guardada de outra regra de Senses não serve: o tamanho não bate.
	defs := cached.DictTr[lang]
	if len(defs) != len(senses) {
		texts := make([]string, len(senses))
		for i, s := range senses {
			texts[i] = s.Definition
		}

		var err error

		defs, err = svc.Translate(ctx, log.With("op", "translate"), texts, lang)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			// Sem tradução, as definições em inglês ainda servem.
			log.Warn("translate definitions failed", "err", err)
			o.emit(evDictResult, res)

			return
		}

		o.saveHistory(log, word, func(e *history.Entry) { e.DictTr[lang] = defs })
	}

	for i := range senses {
		senses[i].Definition = defs[i]
	}

	o.emit(evDictResult, res)
}

// explain usa cached quando não está vazio; senão gera e guarda o texto.
// Devolve true quando a IA disse que a busca não é inglês.
func (o *overlay) explain(ctx context.Context, log *slog.Logger, svc lookup.Service, req LookupRequest, word string, length lookup.Length, key, cached string) bool {
	if cached != "" {
		log.Debug("cache hit")
		o.emit(evExplainChunk, ExplainChunk{ID: req.ID, Text: cached})
		o.emit(evExplainEnd, ExplainEnd{ID: req.ID})

		return false
	}

	var text strings.Builder

	err := svc.Explain(ctx, log, word, req.Lang, length, func(chunk string) {
		text.WriteString(chunk)
		o.emit(evExplainChunk, ExplainChunk{ID: req.ID, Text: chunk})
	})
	// Cancelada por outra busca ou pelo overlay fechado: texto pela metade não
	// vai para a tela nem para o histórico, e o frontend repete a busca ao reabrir.
	if ctx.Err() != nil {
		return false
	}

	end := ExplainEnd{ID: req.ID}

	if err != nil {
		log.Error("lookup failed", "err", err)
		end.Error = friendly(err, aiCodes)
	}

	if err == nil {
		if lang, ok := lookup.NotEnglish(text.String()); ok {
			log.Info("not english", "not_english", lang)
			end.NotEnglish, end.Language = true, lang
			o.emit(evExplainEnd, end)

			return true
		}
	}

	if err == nil && text.Len() > 0 {
		o.saveHistory(log, word, func(e *history.Entry) { e.Explain[key] = text.String() })
	}

	o.emit(evExplainEnd, end)

	return false
}

// O frontend troca estes códigos pela frase no idioma da interface (frontend/js/i18n.js);
// o erro técnico vai só para o log.
var dictCodes = map[error]string{
	lookup.ErrUnavailable: "unavailable",
	lookup.ErrRateLimited: "rateLimited",
	nil:                   "failed",
}

var aiCodes = map[error]string{
	lookup.ErrNoLLM:         "noLLM",
	lookup.ErrUnavailable:   "unavailable",
	lookup.ErrRateLimited:   "rateLimited",
	lookup.ErrAuth:          "auth",
	lookup.ErrModelNotFound: "modelNotFound",
	nil:                     "failed",
}

// friendly returns the code for the first error kind err matches; the nil
// key is the fallback.
func friendly(err error, codes map[error]string) string {
	for kind, code := range codes {
		if kind != nil && errors.Is(err, kind) {
			return code
		}
	}

	return codes[nil]
}
