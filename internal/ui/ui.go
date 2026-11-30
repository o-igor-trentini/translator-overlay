// Package ui is the driving adapter: a Wails overlay that calls lookup.Service.
package ui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"translator-overlay/internal/config"
	"translator-overlay/internal/history"
	"translator-overlay/internal/lookup"
)

// SettingsError leva Code quando o frontend tem uma frase para o erro; senão,
// Detail traz o texto técnico.
type SettingsError struct {
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Settings is what the settings view reads and saves.
type Settings struct {
	Config    config.Config `json:"config"`
	Autostart bool          `json:"autostart"` // launch at login
	// Defaults vai só para a tela, que mostra os valores como placeholder.
	Defaults map[config.Provider]config.AI `json:"defaults"`
}

// Shown tells the search view which sections are on.
type Shown struct {
	Lang       lookup.Lang  `json:"lang"`
	UILang     lookup.Lang  `json:"uiLang"`
	Theme      config.Theme `json:"theme"`
	Dictionary bool         `json:"dictionary"`
	AI         bool         `json:"ai"`
	History    []string     `json:"history"` // mais recente primeiro
	Vocab      []string     `json:"vocab"`   // palavras marcadas com ★
}

func init() {
	application.RegisterEvent[LookupRequest](evLookup)
	application.RegisterEvent[Settings](evSettingsSave)
	application.RegisterEvent[VocabToggle](evVocabToggle)
}

// Player is the port for pausing media while the overlay is open.
type Player interface {
	PauseIfPlaying()
	Resume() // only resumes what PauseIfPlaying paused
}

// autostart e shortcuts são o application.App do Wails; interfaces para os
// testes rodarem sem ele.
type autostart interface {
	IsEnabled() (bool, error)
	Enable() error
	Disable() error
}

type shortcuts interface {
	Register(accelerator string, callback func()) error
	Unregister(accelerator string) error
}

type overlay struct {
	log       *slog.Logger
	logLevel  *slog.LevelVar
	emit      func(name string, data ...any) bool
	autostart autostart
	shortcuts shortcuts
	history   *history.Store
	vocab     *history.Store
	downloads string // pasta onde a exportação do vocabulário é gravada
	newLLM    func(config.AI) (lookup.LLM, error)
	toggle    func()

	saveMu sync.Mutex // one settings save at a time

	mu     sync.Mutex // guards the fields below
	svc    lookup.Service
	cfg    config.Config
	cancel context.CancelFunc
}

func (o *overlay) shown() Shown {
	o.mu.Lock()
	defer o.mu.Unlock()

	return Shown{Lang: o.cfg.ExplainLang, UILang: o.cfg.UILang, Theme: o.cfg.Theme, Dictionary: o.cfg.Dictionary, AI: o.cfg.AIEnabled, History: o.history.Words(), Vocab: o.vocab.Words()}
}

// newTraceID identifica uma operação (um lookup, uma gravação de ajustes) em
// todas as linhas de log que ela gera, inclusive as dos adapters.
func newTraceID() string { return rand.Text()[:12] }

func (o *overlay) settings() Settings {
	o.mu.Lock()
	cfg := o.cfg
	o.mu.Unlock()

	on, err := o.autostart.IsEnabled()
	if err != nil {
		o.log.Warn("autostart status unknown", "err", err)
	}

	return Settings{Config: cfg, Autostart: on, Defaults: config.ProviderDefaults}
}

// saveSettings applies s and persists it; on error nothing the user can notice changes.
func (o *overlay) saveSettings(log *slog.Logger, s Settings) error {
	o.saveMu.Lock()
	defer o.saveMu.Unlock()

	c := s.Config
	if !c.Dictionary && !c.AIEnabled {
		return errNoSections
	}

	if c.ExplainLength != lookup.LengthShort && c.ExplainLength != lookup.LengthLong {
		return errLength
	}

	if c.Shortcut == "" {
		return errNoShortcut
	}

	if c.HistorySize < config.MinHistorySize || c.HistorySize > config.MaxHistorySize {
		return errHistorySize
	}

	c.ExplainLang = lookup.NormalizeLang(c.ExplainLang)
	if c.UILang != lookup.LangPT {
		c.UILang = lookup.LangEN
	}

	if c.Theme != config.ThemeLight && c.Theme != config.ThemeDark {
		c.Theme = config.ThemeSystem
	}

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
		if err := o.registerShortcut(c.Shortcut); err != nil {
			return err
		}

		if err := o.shortcuts.Unregister(old.Shortcut); err != nil {
			log.Warn("unregister old shortcut failed", "shortcut", old.Shortcut, "err", err)
		}
	}

	if on, err := o.autostart.IsEnabled(); err != nil || on != s.Autostart {
		if s.Autostart {
			err = o.autostart.Enable()
		} else {
			err = o.autostart.Disable()
		}

		if err != nil {
			return fmt.Errorf("launch at login: %w", err)
		}
	}

	o.mu.Lock()
	o.cfg, o.svc = c, svc
	o.mu.Unlock()
	o.logLevel.Set(c.LogLevel)

	if c.HistorySize != old.HistorySize {
		if err := o.history.SetLimit(c.HistorySize); err != nil {
			log.Warn("save history failed", "err", err)
		}
	}

	if err := c.Save(); err != nil {
		return err
	}

	log.Info("settings saved", "provider", c.AI.Provider, "shortcut", c.Shortcut, "log_level", c.LogLevel)

	return nil
}

func (o *overlay) clearHistory() {
	log := o.log.With("trace_id", newTraceID(), "op", "clear_history")
	if err := o.history.Clear(); err != nil {
		log.Error("clear history failed", "err", err)
		o.emit(evSettingsError, settingsError(errClearHistory))

		return
	}

	log.Info("history cleared")
	o.emit(evHistoryCleared)
}

func (o *overlay) save(s Settings) {
	log := o.log.With("trace_id", newTraceID(), "op", "save_settings")
	if err := o.saveSettings(log, s); err != nil {
		log.Warn("settings rejected", "err", err)
		o.emit(evSettingsError, settingsError(err))

		return
	}

	o.emit(evSettingsSaved, o.shown())
}

func (o *overlay) registerShortcut(shortcut string) error {
	if err := o.shortcuts.Register(shortcut, o.toggle); err != nil {
		return fmt.Errorf("shortcut %q: %w", shortcut, err)
	}

	return nil
}

// Deps is everything the overlay needs; the bootstrap package builds it.
type Deps struct {
	Log      *slog.Logger
	LogLevel *slog.LevelVar // the settings view changes it while the app runs
	Assets   fs.FS
	Service  lookup.Service // LLM may be nil when the AI config is invalid
	NewLLM   func(config.AI) (lookup.LLM, error)
	Player   Player
	History  *history.Store
	Vocab    *history.Store // sem limite; limpar o histórico não mexe nele
	Config   config.Config  // Shortcut is a Wails accelerator, e.g. "Option+Space"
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
	o := &overlay{
		log: d.Log, logLevel: d.LogLevel, emit: app.Event.Emit, autostart: app.Autostart, shortcuts: app.GlobalShortcut,
		svc: d.Service, cfg: d.Config, newLLM: d.NewLLM, history: d.History, vocab: d.Vocab,
	}

	if home, err := os.UserHomeDir(); err == nil {
		o.downloads = filepath.Join(home, "Downloads")
	}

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
		o.cancelLookup()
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
		app.Event.Emit(evOverlayShown, o.shown())
		o.warm()
	}
	if err := o.registerShortcut(shortcut); err != nil {
		if shortcut == d.DefaultShortcut {
			return err
		}

		d.Log.Warn("shortcut rejected, using default", "shortcut", shortcut, "default", d.DefaultShortcut, "err", err)

		shortcut = d.DefaultShortcut
		if err := o.registerShortcut(shortcut); err != nil {
			return err
		}

		o.cfg.Shortcut = shortcut // settings show what actually works
	}

	app.Event.On(evOverlayHide, func(*application.CustomEvent) { hide() })
	app.Event.On(evLookup, func(e *application.CustomEvent) { o.lookup(e.Data.(LookupRequest)) })
	app.Event.On(evSettingsGet, func(*application.CustomEvent) { o.emit(evSettings, o.settings()) })
	app.Event.On(evHistoryClear, func(*application.CustomEvent) { o.clearHistory() })
	app.Event.On(evVocabToggle, func(e *application.CustomEvent) { o.toggleVocab(e.Data.(VocabToggle)) })
	app.Event.On(evVocabExport, func(*application.CustomEvent) { o.exportVocab() })
	app.Event.On(evSettingsSave, func(e *application.CustomEvent) { o.save(e.Data.(Settings)) })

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

var (
	errNoSections   = errors.New("turn on the dictionary, the AI or both")
	errLength       = fmt.Errorf("explanation length must be %q or %q", lookup.LengthShort, lookup.LengthLong)
	errNoShortcut   = errors.New("pick a shortcut")
	errClearHistory = errors.New("clear history failed")
	errExportVocab  = errors.New("export vocabulary failed")
	errHistorySize  = fmt.Errorf("history size must be between %d and %d", config.MinHistorySize, config.MaxHistorySize)
)

var settingsCodes = map[error]string{
	errNoSections:   "noSections",
	errLength:       "length",
	errNoShortcut:   "noShortcut",
	errHistorySize:  "historySize",
	errClearHistory: "clearHistory",
	errExportVocab:  "exportVocab",
}

// settingsError manda o código quando há um; os demais erros (fornecedor de IA,
// atalho recusado pelo sistema) vão como texto técnico.
func settingsError(err error) SettingsError {
	if code, ok := settingsCodes[err]; ok {
		return SettingsError{Code: code}
	}

	return SettingsError{Detail: err.Error()}
}
