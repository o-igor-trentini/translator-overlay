// Package bootstrap is the composition root: it reads the config, builds every
// adapter and injects them into the UI. It is the only place that knows which
// concrete implementation backs each port.
package bootstrap

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"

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
	llm, err := NewLLM(cfg.AI)
	if err != nil {
		p, _ := config.Path()
		return ui.Deps{}, fmt.Errorf("%s: %w", p, err)
	}
	plat := newPlatform()
	return ui.Deps{
		Assets:   assets,
		Service:  lookup.Service{Dict: dictionaryapi.New(), LLM: llm},
		Player:   plat.player,
		Config:   cfg,
		Shortcut: cmp.Or(os.Getenv("OVERLAY_SHORTCUT"), cfg.Shortcut, plat.defaultShortcut),
	}, nil
}
