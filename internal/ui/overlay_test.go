package ui

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"translator-overlay/internal/config"
	"translator-overlay/internal/history"
	"translator-overlay/internal/lookup"
)

// O Go e o frontend precisam usar os mesmos nomes de evento.
func TestEventsMatchFrontend(t *testing.T) {
	t.Parallel()

	f, err := parser.ParseFile(token.NewFileSet(), "events.go", nil, 0)
	require.NoError(t, err)

	var goNames []string

	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			s, _ := strconv.Unquote(lit.Value)
			goNames = append(goNames, s)
		}

		return true
	})

	src, err := os.ReadFile("../../frontend/js/events.js")
	require.NoError(t, err)

	var jsNames []string
	for _, m := range regexp.MustCompile(`:\s*'([^']+)'`).FindAllStringSubmatch(string(src), -1) {
		jsNames = append(jsNames, m[1])
	}

	require.NotEmpty(t, goNames)
	assert.ElementsMatch(t, goNames, jsNames)
}

type event struct {
	name string
	data any
}

// recorder faz o papel do app.Event.Emit; lookup emite de goroutines.
type recorder struct {
	mu     sync.Mutex
	events []event
}

func (r *recorder) emit(name string, data ...any) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	var d any
	if len(data) > 0 {
		d = data[0]
	}

	r.events = append(r.events, event{name, d})

	return true
}

func (r *recorder) named(name string) []any {
	r.mu.Lock()
	defer r.mu.Unlock()

	var out []any

	for _, e := range r.events {
		if e.name == name {
			out = append(out, e.data)
		}
	}

	return out
}

// waitFor espera n eventos com esse nome e devolve todos.
func (r *recorder) waitFor(t *testing.T, name string, n int) []any {
	t.Helper()
	require.Eventually(t, func() bool { return len(r.named(name)) >= n }, time.Second, time.Millisecond, name)

	return r.named(name)
}

type fakeDict struct {
	entries []lookup.Entry
	err     error

	mu    sync.Mutex
	calls int
}

func (f *fakeDict) Lookup(context.Context, *slog.Logger, string) ([]lookup.Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls++

	return f.entries, f.err
}

// fakeLLM responde explain com text e a tradução com translated.
type fakeLLM struct {
	text, translated string
	err              error

	mu      sync.Mutex
	explain int
}

func (f *fakeLLM) Stream(_ context.Context, _ *slog.Logger, system, _ string, onText func(string)) error {
	if f.err != nil {
		return f.err
	}

	if strings.Contains(system, "You translate") {
		onText(f.translated)
		return nil
	}

	f.mu.Lock()
	f.explain++
	f.mu.Unlock()
	onText(f.text)

	return nil
}

func (f *fakeLLM) explainCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.explain
}

type fakeAutostart struct {
	on  bool
	err error // devolvido por Enable e Disable
}

func (f *fakeAutostart) IsEnabled() (bool, error) { return f.on, nil }
func (f *fakeAutostart) Enable() error {
	if f.err == nil {
		f.on = true
	}

	return f.err
}
func (f *fakeAutostart) Disable() error {
	if f.err == nil {
		f.on = false
	}

	return f.err
}

type fakeShortcuts struct {
	registered map[string]bool
	reject     string // acelerador que o sistema recusa
}

func (f *fakeShortcuts) Register(acc string, _ func()) error {
	if acc == f.reject {
		return errors.New("rejected")
	}

	f.registered[acc] = true

	return nil
}

func (f *fakeShortcuts) Unregister(acc string) error {
	delete(f.registered, acc)
	return nil
}

var bloke = []lookup.Entry{{
	Word: "bloke", Phonetic: "/bləʊk/", Audio: "bloke.mp3",
	Meanings: []lookup.Meaning{{PartOfSpeech: "noun", Definitions: []lookup.Definition{{Definition: "A man."}}}},
}}

func newTestOverlay(t *testing.T, dict *fakeDict, llm lookup.LLM, cfg config.Config) (*overlay, *recorder) {
	t.Helper()
	dir := t.TempDir()
	hist, err := history.Load(filepath.Join(dir, "history.json"), 10)
	require.NoError(t, err)
	vocab, err := history.Load(filepath.Join(dir, "vocabulary.json"), math.MaxInt)
	require.NoError(t, err)

	rec := &recorder{}
	svc := lookup.Service{Dict: dict, LLM: llm}

	return &overlay{
		log:       slog.New(slog.DiscardHandler),
		logLevel:  new(slog.LevelVar),
		emit:      rec.emit,
		autostart: &fakeAutostart{},
		shortcuts: &fakeShortcuts{registered: map[string]bool{}},
		history:   hist,
		vocab:     vocab,
		downloads: dir,
		newLLM:    func(config.AI) (lookup.LLM, error) { return llm, nil },
		svc:       svc,
		cfg:       cfg,
	}, rec
}

func TestLookup(t *testing.T) {
	t.Parallel()
	// Explicação em inglês: a IA não traduz o dicionário.
	cfg := config.Default()
	cfg.ExplainLang = lookup.LangEN

	t.Run("word shows dictionary and explanation and saves both", func(t *testing.T) {
		t.Parallel()

		dict := &fakeDict{entries: bloke}
		o, rec := newTestOverlay(t, dict, &fakeLLM{text: "MEANING: a man"}, cfg)
		o.lookup(LookupRequest{ID: 1, Word: " bloke ", Lang: lookup.LangEN})

		res := rec.waitFor(t, evDictResult, 1)[0].(DictResult)
		assert.Equal(t, DictResult{ID: 1, Word: "bloke", Phonetic: "/bləʊk/", Audio: "bloke.mp3", Senses: []lookup.Sense{{PartOfSpeech: "noun", Definition: "A man."}}}, res)
		rec.waitFor(t, evExplainEnd, 1)
		assert.Equal(t, []any{ExplainChunk{ID: 1, Text: "MEANING: a man"}}, rec.named(evExplainChunk))
		assert.Equal(t, []any{ExplainEnd{ID: 1}}, rec.named(evExplainEnd))

		require.Eventually(t, func() bool {
			e, _ := o.history.Get("bloke")
			return e.Dict != nil && e.Explain[history.ExplainKey(lookup.PromptVersion, lookup.LangEN, cfg.ExplainLength)] != ""
		}, time.Second, time.Millisecond)
	})

	t.Run("phrase skips the dictionary", func(t *testing.T) {
		t.Parallel()

		dict := &fakeDict{entries: bloke}
		o, rec := newTestOverlay(t, dict, &fakeLLM{text: "MEANING: boa sorte"}, cfg)
		o.lookup(LookupRequest{ID: 1, Word: "break a leg", Lang: lookup.LangEN})

		rec.waitFor(t, evExplainEnd, 1)
		assert.Empty(t, rec.named(evDictResult))
		assert.Zero(t, dict.calls)
		require.Eventually(t, func() bool {
			e, _ := o.history.Get("break a leg")
			return e.Explain[history.ExplainKey(lookup.PhrasePromptVersion, lookup.LangEN, cfg.ExplainLength)] != ""
		}, time.Second, time.Millisecond, "frase guarda com a versão do prompt de frases")
	})

	t.Run("blank word does nothing", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{}, cfg)
		o.lookup(LookupRequest{ID: 1, Word: "   "})
		assert.Empty(t, o.history.Words())
		assert.Empty(t, rec.events)
	})

	t.Run("sections turned off are not looked up", func(t *testing.T) {
		t.Parallel()

		off := cfg
		off.Dictionary, off.AIEnabled = false, false
		dict := &fakeDict{}
		o, rec := newTestOverlay(t, dict, &fakeLLM{}, off)
		o.lookup(LookupRequest{ID: 1, Word: "bloke"})
		assert.Equal(t, []string{"bloke"}, o.history.Words(), "a busca entra no histórico mesmo assim")
		assert.Empty(t, rec.events)
		assert.Zero(t, dict.calls)
	})
}

// blockingLLM manda um pedaço e só termina quando a busca é cancelada.
type blockingLLM struct{ started chan struct{} }

func (b blockingLLM) Stream(ctx context.Context, _ *slog.Logger, _, _ string, onText func(string)) error {
	onText("MEANING: pela")
	close(b.started)
	<-ctx.Done()

	return ctx.Err()
}

func TestCancelLookup(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.Dictionary = false
	llm := blockingLLM{started: make(chan struct{})}
	o, rec := newTestOverlay(t, &fakeDict{}, llm, cfg)

	o.lookup(LookupRequest{ID: 1, Word: "bloke", Lang: lookup.LangEN})
	<-llm.started
	o.cancelLookup()

	assert.Never(t, func() bool { return len(rec.named(evExplainEnd)) > 0 }, 100*time.Millisecond, 5*time.Millisecond,
		"explicação cancelada não termina na tela")

	e, _ := o.history.Get("bloke")
	assert.Empty(t, e.Explain, "texto pela metade não vai para o histórico")
}

type warmLLM struct {
	fakeLLM

	warmed atomic.Bool
}

func (w *warmLLM) Warm(context.Context) error {
	w.warmed.Store(true)
	return nil
}

func TestWarm(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		provider config.Provider
		aiOn     bool
		want     bool
	}{
		{name: "ollama warms the model", provider: config.ProviderOllama, aiOn: true, want: true},
		{name: "paid provider never warms", provider: config.ProviderAnthropic, aiOn: true},
		{name: "AI off never warms", provider: config.ProviderOllama},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.Default()
			cfg.AIEnabled, cfg.AI.Provider = tt.aiOn, tt.provider
			llm := &warmLLM{}
			o, _ := newTestOverlay(t, &fakeDict{}, llm, cfg)

			o.warm()

			if tt.want {
				assert.Eventually(t, llm.warmed.Load, time.Second, time.Millisecond)
			} else {
				assert.Never(t, llm.warmed.Load, 50*time.Millisecond, 5*time.Millisecond)
			}
		})
	}
}

func TestLookupCache(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.ExplainLang = lookup.LangEN
	key := history.ExplainKey(lookup.PromptVersion, lookup.LangEN, cfg.ExplainLength)

	tests := []struct {
		name        string
		fresh       bool
		wantText    string
		wantLLMHits int
	}{
		{name: "cached explanation is served", wantText: "cached"},
		{name: "fresh asks the AI again", fresh: true, wantText: "new", wantLLMHits: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dict, llm := &fakeDict{}, &fakeLLM{text: "new"}
			o, rec := newTestOverlay(t, dict, llm, cfg)
			require.NoError(t, o.history.Update("bloke", func(e *history.Entry) {
				e.Dict = bloke
				e.Explain[key] = "cached"
			}))

			o.lookup(LookupRequest{ID: 7, Word: "bloke", Lang: lookup.LangEN, Fresh: tt.fresh})
			rec.waitFor(t, evExplainEnd, 1)
			rec.waitFor(t, evDictResult, 1)
			assert.Equal(t, []any{ExplainChunk{ID: 7, Text: tt.wantText}}, rec.named(evExplainChunk))
			assert.Equal(t, tt.wantLLMHits, llm.explainCalls())
			assert.Zero(t, dict.calls, "dicionário vem do histórico")
		})
	}
}

func TestLookupErrors(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.ExplainLang = lookup.LangEN

	t.Run("dictionary error sends a code", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{err: fmt.Errorf("x: %w", lookup.ErrRateLimited)}, &fakeLLM{text: "ok"}, cfg)
		o.lookup(LookupRequest{ID: 1, Word: "bloke"})
		assert.Equal(t, DictResult{ID: 1, Error: "rateLimited"}, rec.waitFor(t, evDictResult, 1)[0])
	})

	t.Run("AI error sends a code and saves nothing", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{err: fmt.Errorf("x: %w", lookup.ErrAuth)}, cfg)
		o.lookup(LookupRequest{ID: 1, Word: "bloke"})
		assert.Equal(t, ExplainEnd{ID: 1, Error: "auth"}, rec.waitFor(t, evExplainEnd, 1)[0])

		e, _ := o.history.Get("bloke")
		assert.Empty(t, e.Explain)
	})

	t.Run("AI not configured", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{}, nil, cfg)
		o.lookup(LookupRequest{ID: 1, Word: "bloke"})
		assert.Equal(t, ExplainEnd{ID: 1, Error: "noLLM"}, rec.waitFor(t, evExplainEnd, 1)[0])
	})
}

func TestLookupTranslatesDictionary(t *testing.T) {
	t.Parallel()

	cfg := config.Default() // explicação em pt

	t.Run("only the translated result is sent, and saved", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{entries: bloke}, &fakeLLM{text: "MEANING: cara", translated: "1. Um homem."}, cfg)
		o.lookup(LookupRequest{ID: 1, Word: "bloke", Lang: lookup.LangPT})

		got := rec.waitFor(t, evDictResult, 1)
		rec.waitFor(t, evExplainEnd, 1)
		require.Len(t, rec.named(evDictResult), 1, "sem a versão em inglês antes")
		assert.Equal(t, "Um homem.", got[0].(DictResult).Senses[0].Definition)
		assert.Equal(t, "substantivo", got[0].(DictResult).Senses[0].PartOfSpeech)
		require.Eventually(t, func() bool {
			e, _ := o.history.Get("bloke")
			return len(e.DictTr[lookup.LangPT]) == 1
		}, time.Second, time.Millisecond)
	})

	t.Run("saved translation is reused", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{text: "MEANING: cara"}, cfg)
		require.NoError(t, o.history.Update("bloke", func(e *history.Entry) {
			e.Dict = bloke
			e.DictTr[lookup.LangPT] = []string{"Um sujeito."}
		}))
		o.lookup(LookupRequest{ID: 1, Word: "bloke", Lang: lookup.LangPT})

		got := rec.waitFor(t, evDictResult, 1)
		rec.waitFor(t, evExplainEnd, 1)
		require.Len(t, rec.named(evDictResult), 1, "sem a versão em inglês antes")
		assert.Equal(t, "Um sujeito.", got[0].(DictResult).Senses[0].Definition)
	})

	t.Run("failed translation keeps the english result", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{entries: bloke}, &fakeLLM{text: "MEANING: cara", translated: "sem números"}, cfg)
		o.lookup(LookupRequest{ID: 1, Word: "bloke", Lang: lookup.LangPT})
		rec.waitFor(t, evExplainEnd, 1)
		got := rec.waitFor(t, evDictResult, 1)
		assert.Len(t, got, 1)
		assert.Equal(t, "A man.", got[0].(DictResult).Senses[0].Definition)
	})
}

func TestLookupNotEnglish(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	// O dicionário acha a palavra e grava no histórico; mesmo assim ela sai.
	o, rec := newTestOverlay(t, &fakeDict{entries: bloke}, &fakeLLM{text: "NOT_ENGLISH: português", translated: "1. Um homem."}, cfg)
	require.NoError(t, o.history.Update("run", nil))

	o.lookup(LookupRequest{ID: 1, Word: "bloke", Lang: lookup.LangPT})
	assert.Equal(t, ExplainEnd{ID: 1, NotEnglish: true, Language: "português"}, rec.waitFor(t, evExplainEnd, 1)[0])
	rec.waitFor(t, evDictResult, 1)
	require.Eventually(t, func() bool {
		_, ok := o.history.Get("bloke")
		return !ok
	}, time.Second, time.Millisecond, "sai do histórico")
	assert.Equal(t, []string{"run"}, o.history.Words())
}

func validSettings() Settings {
	c := config.Default()
	c.Shortcut = "Option+Space"

	return Settings{Config: c}
}

func TestSaveSettingsRejects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		edit    func(*Settings)
		newLLM  func(config.AI) (lookup.LLM, error)
		wantErr error
	}{
		{name: "no section", edit: func(s *Settings) { s.Config.Dictionary, s.Config.AIEnabled = false, false }, wantErr: errNoSections},
		{name: "bad length", edit: func(s *Settings) { s.Config.ExplainLength = "huge" }, wantErr: errLength},
		{name: "no shortcut", edit: func(s *Settings) { s.Config.Shortcut = "" }, wantErr: errNoShortcut},
		{name: "history too small", edit: func(s *Settings) { s.Config.HistorySize = config.MinHistorySize - 1 }, wantErr: errHistorySize},
		{name: "history too big", edit: func(s *Settings) { s.Config.HistorySize = config.MaxHistorySize + 1 }, wantErr: errHistorySize},
		{
			name:    "bad AI config",
			edit:    func(s *Settings) { s.Config.AI.Provider = "gemini" },
			newLLM:  func(config.AI) (lookup.LLM, error) { return nil, errors.New("unknown provider") },
			wantErr: errors.New("unknown provider"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := validSettings()

			o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{}, s.Config)
			if tt.newLLM != nil {
				o.newLLM = tt.newLLM
			}

			tt.edit(&s)
			o.save(s)
			assert.Equal(t, []any{settingsError(tt.wantErr)}, rec.named(evSettingsError))
			assert.Empty(t, rec.named(evSettingsSaved))
			assert.Equal(t, validSettings().Config, o.cfg, "nada muda")
		})
	}
}

// Grava o config.json: usa t.Setenv, então não roda em paralelo.
func TestSaveSettingsApplies(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)            // macOS
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux

	old := validSettings()
	o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{}, old.Config)
	sc := o.shortcuts.(*fakeShortcuts)
	sc.registered[old.Config.Shortcut] = true
	newLLM := &fakeLLM{text: "novo"}
	o.newLLM = func(config.AI) (lookup.LLM, error) { return newLLM, nil }

	s := old
	s.Autostart = true
	s.Config.Shortcut = "Ctrl+T"
	s.Config.UILang = "xx"
	s.Config.Theme = "xx"
	s.Config.ExplainLang = "xx"
	s.Config.LogLevel = slog.LevelDebug
	s.Config.HistorySize = 20
	s.Config.AI = config.AI{Provider: config.ProviderAnthropic, APIKey: "k"}
	o.save(s)

	require.Empty(t, rec.named(evSettingsError))
	shown := rec.named(evSettingsSaved)
	require.Len(t, shown, 1)
	assert.Equal(t, lookup.LangEN, shown[0].(Shown).UILang, "idioma da interface desconhecido vira en")
	assert.Equal(t, config.ThemeSystem, shown[0].(Shown).Theme, "tema desconhecido vira system")
	assert.Equal(t, lookup.LangPT, shown[0].(Shown).Lang, "idioma da explicação desconhecido vira pt")
	assert.Equal(t, map[string]bool{"Ctrl+T": true}, sc.registered, "troca o atalho")
	assert.True(t, o.autostart.(*fakeAutostart).on)
	assert.Equal(t, slog.LevelDebug, o.logLevel.Level())
	assert.Same(t, newLLM, o.svc.LLM.(*fakeLLM))

	saved, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, o.cfg, saved)

	t.Run("rejected shortcut keeps the old one", func(t *testing.T) {
		sc.reject = "Cmd+Shift+Space"
		bad := s
		bad.Config.Shortcut = sc.reject
		o.save(bad)
		assert.Len(t, rec.named(evSettingsError), 1)
		assert.Equal(t, "Ctrl+T", o.cfg.Shortcut)
		assert.True(t, sc.registered["Ctrl+T"])
	})

	t.Run("autostart failure is reported", func(t *testing.T) {
		o.autostart.(*fakeAutostart).err = errors.New("denied")
		off := s
		off.Autostart = false
		o.save(off)

		errs := rec.named(evSettingsError)
		assert.Equal(t, SettingsError{Detail: "launch at login: denied"}, errs[len(errs)-1])
	})
}

func TestClearHistory(t *testing.T) {
	t.Parallel()
	t.Run("clears and tells the frontend", func(t *testing.T) {
		t.Parallel()
		o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{}, config.Default())
		require.NoError(t, o.history.Update("bloke", nil))
		o.clearHistory()
		assert.Empty(t, o.history.Words())
		assert.Len(t, rec.named(evHistoryCleared), 1)
	})

	t.Run("write failure sends a code", func(t *testing.T) {
		t.Parallel()
		// Um arquivo no lugar da pasta impede a gravação.
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))
		// Load já reclama de não conseguir ler, mas devolve um Store utilizável.
		hist, _ := history.Load(filepath.Join(blocker, "history.json"), 10)
		o, rec := newTestOverlay(t, &fakeDict{}, &fakeLLM{}, config.Default())
		o.history = hist
		o.clearHistory()
		assert.Equal(t, []any{SettingsError{Code: "clearHistory"}}, rec.named(evSettingsError))
		assert.Empty(t, rec.named(evHistoryCleared))
	})
}

func TestSettingsAndShown(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	o, _ := newTestOverlay(t, &fakeDict{}, &fakeLLM{}, cfg)
	o.autostart.(*fakeAutostart).on = true
	require.NoError(t, o.history.Update("bloke", nil))

	assert.Equal(t, Settings{Config: cfg, Autostart: true, Defaults: config.ProviderDefaults}, o.settings())
	assert.Equal(t, Shown{Lang: cfg.ExplainLang, UILang: cfg.UILang, Theme: config.ThemeSystem, Dictionary: true, AI: true, History: []string{"bloke"}, Vocab: []string{}}, o.shown())
}
