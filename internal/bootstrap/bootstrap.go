// Package bootstrap is the composition root: it reads the config, builds every
// adapter and injects them into the UI. It is the only place that knows which
// concrete implementation backs each port.
package bootstrap

import (
	"cmp"
	"fmt"
	"io/fs"
	"log"

	"translator-overlay/internal/adapters/dictionaryapi"
	"translator-overlay/internal/config"
	"translator-overlay/internal/lookup"
	"translator-overlay/internal/ui"
)

// platform holds what differs per operating system; see platform_*.go.
type platform struct {
	defaultShortcut string
	player          ui.Player
}

// Run wires the app and blocks until it quits.
func Run(assets fs.FS) error {
	deps, err := build(assets)
	if err != nil {
		return err
	}
	return ui.Run(deps)
}

func build(assets fs.FS) (ui.Deps, error) {
	cfg, err := config.Load()
	if err != nil {
		return ui.Deps{}, fmt.Errorf("load config: %w", err)
	}
	// A bad AI config must not stop the app: it is fixed from the settings view.
	llm, err := NewLLM(cfg.AI)
	if err != nil {
		log.Printf("AI disabled until fixed in settings: %v", err)
	}
	plat := newPlatform()
	cfg.Shortcut = cmp.Or(cfg.Shortcut, plat.defaultShortcut)
	return ui.Deps{
		Assets:  assets,
		Service: lookup.Service{Dict: dictionaryapi.New(), LLM: llm},
		NewLLM:  NewLLM,
		Player:  plat.player,
		Config:  cfg,

		DefaultShortcut: plat.defaultShortcut,
	}, nil
}
