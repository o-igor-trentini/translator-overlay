// Package ui is the driving adapter: a Wails overlay that calls lookup.Service.
package ui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"translator-overlay/internal/config"
	"translator-overlay/internal/lookup"
)

type LookupRequest struct {
	ID   int    `json:"id"`
	Word string `json:"word"`
	Lang string `json:"lang"`
}

type DictResult struct {
	ID      int            `json:"id"`
	Entries []lookup.Entry `json:"entries"`
	Error   string         `json:"error,omitempty"`
}

type ExplainChunk struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

type ExplainEnd struct {
	ID    int    `json:"id"`
	Error string `json:"error,omitempty"`
}

// Settings is what the settings view reads and saves.
type Settings struct {
	Config    config.Config `json:"config"`
	Autostart bool          `json:"autostart"` // launch at login
}

// Shown tells the search view which sections are on.
type Shown struct {
	Lang       string `json:"lang"`
	Dictionary bool   `json:"dictionary"`
	AI         bool   `json:"ai"`
}

func init() {
	application.RegisterEvent[LookupRequest]("lookup")
	application.RegisterEvent[string]("config:lang")
	application.RegisterEvent[Settings]("settings:save")
}

// Player is the port for pausing media while the overlay is open.
type Player interface {
	PauseIfPlaying()
	Resume() // only resumes what PauseIfPlaying paused
}

type overlay struct {
	log      *slog.Logger
	logLevel *slog.LevelVar
	app      *application.App
	newLLM   func(config.AI) (lookup.LLM, error)
	toggle   func()

	saveMu sync.Mutex // one settings save at a time

	mu     sync.Mutex // guards the fields below
	svc    lookup.Service
	cfg    config.Config
	cancel context.CancelFunc
}

func (o *overlay) shown() Shown {
	o.mu.Lock()
	defer o.mu.Unlock()
	return Shown{Lang: o.cfg.ExplainLang, Dictionary: o.cfg.Dictionary, AI: o.cfg.AIEnabled}
}

// newTraceID identifica uma operação (um lookup, uma gravação de ajustes) em
// todas as linhas de log que ela gera, inclusive as dos adapters.
func newTraceID() string { return rand.Text()[:12] }

func (o *overlay) settings() Settings {
	o.mu.Lock()
	cfg := o.cfg
	o.mu.Unlock()
	on, err := o.app.Autostart.IsEnabled()
	if err != nil {
		o.log.Warn("autostart status unknown", "err", err)
	}
	return Settings{Config: cfg, Autostart: on}
}

// saveSettings applies s and persists it; on error nothing the user can notice changes.
func (o *overlay) saveSettings(log *slog.Logger, s Settings) error {
	o.saveMu.Lock()
	defer o.saveMu.Unlock()
	c := s.Config
	if !c.Dictionary && !c.AIEnabled {
		return errors.New("turn on the dictionary, the AI or both")
	}
	if c.ExplainLength != "short" && c.ExplainLength != "long" {
		return errors.New(`explanation length must be "short" or "long"`)
	}
	if c.Shortcut == "" {
		return errors.New("pick a shortcut")
	}
	c.ExplainLang = lookup.NormalizeLang(c.ExplainLang)

	o.mu.Lock()
	old, svc := o.cfg, o.svc
	o.mu.Unlock()

	if c.AI != old.AI {
		llm, err := o.newLLM(c.AI)
		if err != nil {
			return err
		}
		svc.LLM = llm
	}
	// Not under o.mu: Register runs on the main thread, where toggle takes o.mu.
	if c.Shortcut != old.Shortcut {
		if err := o.app.GlobalShortcut.Register(c.Shortcut, o.toggle); err != nil {
			return fmt.Errorf("shortcut %q: %w", c.Shortcut, err)
		}
		if err := o.app.GlobalShortcut.Unregister(old.Shortcut); err != nil {
			log.Warn("unregister old shortcut failed", "shortcut", old.Shortcut, "err", err)
		}
	}
	if on, err := o.app.Autostart.IsEnabled(); err != nil || on != s.Autostart {
		if s.Autostart {
			err = o.app.Autostart.Enable()
		} else {
			err = o.app.Autostart.Disable()
		}
		if err != nil {
			return fmt.Errorf("launch at login: %w", err)
		}
	}

	o.mu.Lock()
	o.cfg, o.svc = c, svc
	o.mu.Unlock()
	o.logLevel.Set(c.LogLevel)
	if err := c.Save(); err != nil {
		return err
	}
	log.Info("settings saved", "provider", c.AI.Provider, "shortcut", c.Shortcut, "log_level", c.LogLevel)
	return nil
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
	if cfg.Dictionary {
		go o.define(ctx, log.With("op", "define"), svc, req.ID, word)
	}
	if cfg.AIEnabled {
		go o.explain(ctx, log.With("op", "explain", "provider", cfg.AI.Provider), svc, req, word, cfg.ExplainLength)
	}
}

func (o *overlay) define(ctx context.Context, log *slog.Logger, svc lookup.Service, id int, word string) {
	entries, err := svc.Define(ctx, log, word)
	res := DictResult{ID: id, Entries: entries}
	if err != nil && ctx.Err() == nil {
		log.Error("lookup failed", "err", err)
		res.Error = friendly(err, dictMessages)
	}
	o.app.Event.Emit("dict:result", res)
}

func (o *overlay) explain(ctx context.Context, log *slog.Logger, svc lookup.Service, req LookupRequest, word, length string) {
	err := svc.Explain(ctx, log, word, req.Lang, length, func(text string) {
		o.app.Event.Emit("explain:chunk", ExplainChunk{ID: req.ID, Text: text})
	})
	end := ExplainEnd{ID: req.ID}
	if err != nil && ctx.Err() == nil {
		log.Error("lookup failed", "err", err)
		end.Error = friendly(err, aiMessages)
	}
	o.app.Event.Emit("explain:end", end)
}

func (o *overlay) setLang(lang string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cfg.ExplainLang = lookup.NormalizeLang(lang)
	if err := o.cfg.Save(); err != nil {
		o.log.Error("save config failed", "err", err)
	}
}

// Deps is everything the overlay needs; the bootstrap package builds it.
type Deps struct {
	Log      *slog.Logger
	LogLevel *slog.LevelVar // the settings view changes it while the app runs
	Assets   fs.FS
	Service  lookup.Service // LLM may be nil when the AI config is invalid
	NewLLM   func(config.AI) (lookup.LLM, error)
	Player   Player
	Config   config.Config // Shortcut is a Wails accelerator, e.g. "Option+Space"
	// DefaultShortcut replaces Config.Shortcut when the OS rejects it, so a bad
	// saved shortcut can still be fixed from the settings view.
	DefaultShortcut string
}

// Run shows nothing until d.Config.Shortcut is pressed, then toggles the overlay.
func Run(d Deps) error {
	player, shortcut := d.Player, d.Config.Shortcut
	app := application.New(application.Options{
		Name:   "Translator Overlay",
		Logger: d.Log.With("component", "wails"),
		Mac: application.MacOptions{
			// No Dock icon; keeps the fullscreen app as the active one.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(d.Assets)},
	})
	o := &overlay{log: d.Log, logLevel: d.LogLevel, app: app, svc: d.Service, cfg: d.Config, newLLM: d.NewLLM}

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           "Translator Overlay",
		Width:           760,
		Height:          580,
		Frameless:       true,
		Hidden:          true,
		DisableResize:   true,
		InitialPosition: application.WindowCentered,
		Mac: application.MacWindow{
			WindowClass:      application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{NonActivating: true},
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary,
			WindowLevel: application.MacWindowLevelFloating,
			Backdrop:    application.MacBackdropTranslucent,
			TitleBar:    application.MacTitleBar{AppearsTransparent: true, Hide: true},
		},
	})

	// Every way of closing (shortcut, Esc, clicking away) goes through hide.
	hide := func() {
		win.Hide()
		player.Resume()
	}
	o.toggle = func() {
		if win.IsVisible() {
			hide()
			return
		}
		player.PauseIfPlaying()
		win.Show()
		win.Focus()
		app.Event.Emit("overlay:shown", o.shown())
	}
	if err := app.GlobalShortcut.Register(shortcut, o.toggle); err != nil {
		if shortcut == d.DefaultShortcut {
			return fmt.Errorf("shortcut %q: %w", shortcut, err)
		}
		d.Log.Warn("shortcut rejected, using default", "shortcut", shortcut, "default", d.DefaultShortcut, "err", err)
		shortcut = d.DefaultShortcut
		if err := app.GlobalShortcut.Register(shortcut, o.toggle); err != nil {
			return fmt.Errorf("shortcut %q: %w", shortcut, err)
		}
		o.cfg.Shortcut = shortcut // settings show what actually works
	}

	app.Event.On("overlay:hide", func(*application.CustomEvent) { hide() })
	app.Event.On("lookup", func(e *application.CustomEvent) { o.lookup(e.Data.(LookupRequest)) })
	app.Event.On("config:lang", func(e *application.CustomEvent) { o.setLang(e.Data.(string)) })
	app.Event.On("settings:get", func(*application.CustomEvent) { app.Event.Emit("settings", o.settings()) })
	app.Event.On("settings:save", func(e *application.CustomEvent) {
		log := d.Log.With("trace_id", newTraceID(), "op", "save_settings")
		if err := o.saveSettings(log, e.Data.(Settings)); err != nil {
			log.Warn("settings rejected", "err", err)
			app.Event.Emit("settings:error", err.Error())
			return
		}
		app.Event.Emit("settings:saved", o.shown())
	})

	// NSPanel closes itself on Esc (cancelOperation:); a closed window is destroyed
	// and can't be shown again, so turn every close into a hide.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		hide()
		e.Cancel()
	})
	win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { hide() })

	d.Log.Info("listening", "shortcut", shortcut)
	return app.Run()
}

// O frontend mostra estas frases no lugar do erro técnico, que vai só para o log.
var dictMessages = map[error]string{
	lookup.ErrUnavailable: "The dictionary is offline right now. Try again in a few seconds.",
	lookup.ErrRateLimited: "Too many lookups in a row. Wait a few seconds and try again.",
	nil:                   "The dictionary couldn't answer this time. Try again.",
}

var aiMessages = map[error]string{
	lookup.ErrNoLLM:         "The AI isn't set up yet. Open Settings (⌘,) to choose a provider.",
	lookup.ErrUnavailable:   "Couldn't reach the AI. If you use Ollama, check that it's running.",
	lookup.ErrRateLimited:   "The AI is busy right now. Wait a moment and try again.",
	lookup.ErrAuth:          "The AI rejected the API key. Check it in Settings (⌘,).",
	lookup.ErrModelNotFound: "The AI model wasn't found. Check its name in Settings (⌘,); on Ollama, download it with ollama pull.",
	nil:                     "The AI couldn't answer this time. Try again.",
}

// friendly returns the message for the first error kind err matches; the nil
// key is the fallback.
func friendly(err error, messages map[error]string) string {
	for kind, msg := range messages {
		if kind != nil && errors.Is(err, kind) {
			return msg
		}
	}
	return messages[nil]
}
