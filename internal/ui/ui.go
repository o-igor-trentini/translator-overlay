// Package ui is the driving adapter: a Wails overlay that calls lookup.Service.
package ui

import (
	"cmp"
	"context"
	"io/fs"
	"log"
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

func init() {
	application.RegisterEvent[LookupRequest]("lookup")
	application.RegisterEvent[string]("config:lang")
}

// Player is the port for pausing media while the overlay is open.
type Player interface {
	PauseIfPlaying()
	Resume() // only resumes what PauseIfPlaying paused
}

type overlay struct {
	app *application.App
	svc lookup.Service

	mu     sync.Mutex
	cfg    config.Config
	cancel context.CancelFunc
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
	o.mu.Unlock()

	go func() {
		entries, err := o.svc.Define(ctx, word)
		res := DictResult{ID: req.ID, Entries: entries}
		if err != nil {
			res.Error = err.Error()
		}
		o.app.Event.Emit("dict:result", res)
	}()
	go func() {
		err := o.svc.Explain(ctx, word, req.Lang, func(text string) {
			o.app.Event.Emit("explain:chunk", ExplainChunk{ID: req.ID, Text: text})
		})
		end := ExplainEnd{ID: req.ID}
		if err != nil && ctx.Err() == nil {
			end.Error = err.Error()
		}
		o.app.Event.Emit("explain:end", end)
	}()
}

func (o *overlay) setLang(lang string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cfg.ExplainLang = lookup.NormalizeLang(lang)
	if err := o.cfg.Save(); err != nil {
		log.Printf("save config: %v", err)
	}
}

// Deps is everything the overlay needs; the bootstrap package builds it.
type Deps struct {
	Assets   fs.FS
	Service  lookup.Service
	Player   Player
	Config   config.Config
	Shortcut string // Wails accelerator, e.g. "Option+Space"
}

// Run shows nothing until d.Shortcut is pressed, then toggles the overlay.
func Run(d Deps) error {
	player, shortcut := d.Player, d.Shortcut
	app := application.New(application.Options{
		Name: "Translator Overlay",
		Mac: application.MacOptions{
			// No Dock icon; keeps the fullscreen app as the active one.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(d.Assets)},
	})
	o := &overlay{app: app, svc: d.Service, cfg: d.Config}

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:           "Translator Overlay",
		Width:           680,
		Height:          480,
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
	toggle := func() {
		if win.IsVisible() {
			hide()
			return
		}
		player.PauseIfPlaying()
		win.Show()
		win.Focus()
		o.mu.Lock()
		lang := cmp.Or(o.cfg.ExplainLang, "pt")
		o.mu.Unlock()
		app.Event.Emit("overlay:shown", lang)
	}
	if err := app.GlobalShortcut.Register(shortcut, toggle); err != nil {
		return err
	}

	app.Event.On("overlay:hide", func(*application.CustomEvent) { hide() })
	app.Event.On("lookup", func(e *application.CustomEvent) { o.lookup(e.Data.(LookupRequest)) })
	app.Event.On("config:lang", func(e *application.CustomEvent) { o.setLang(e.Data.(string)) })

	// NSPanel closes itself on Esc (cancelOperation:); a closed window is destroyed
	// and can't be shown again, so turn every close into a hide.
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		hide()
		e.Cancel()
	})
	win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { hide() })

	log.Printf("listening on %s", shortcut)
	return app.Run()
}
