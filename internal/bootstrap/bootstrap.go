// Package bootstrap is the composition root: it reads the config, builds every
// adapter and injects them into the UI. It is the only place that knows which
// concrete implementation backs each port.
package bootstrap

import (
	"cmp"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"

	"translator-overlay/internal/adapters/dictionaryapi"
	"translator-overlay/internal/config"
	"translator-overlay/internal/history"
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
	// Começa em INFO e passa ao nível salvo assim que a config é lida.
	level := new(slog.LevelVar)
	log := newLogger(level)
	// O que o Wails ou alguma lib mandar ao logger padrão cai nas mesmas saídas.
	slog.SetDefault(log)

	deps, err := build(log, level, assets)
	if err != nil {
		return err
	}

	return ui.Run(deps)
}

func build(log *slog.Logger, level *slog.LevelVar, assets fs.FS) (ui.Deps, error) {
	cfg, err := config.Load()
	if err != nil {
		return ui.Deps{}, fmt.Errorf("load config: %w", err)
	}

	level.Set(cfg.LogLevel)
	// A bad AI config must not stop the app: it is fixed from the settings view.
	llm, err := NewLLM(cfg.AI)
	if err != nil {
		log.Warn("AI disabled until fixed in settings", "provider", cfg.AI.Provider, "err", err)
	}

	cfgPath, err := config.Path()
	if err != nil {
		return ui.Deps{}, fmt.Errorf("history path: %w", err)
	}

	dir := filepath.Dir(cfgPath)

	hist, err := history.Load(filepath.Join(dir, "history.json"), cfg.HistorySize)
	if err != nil {
		log.Warn("history reset", "err", err)
	}

	// Mesmo formato do histórico, sem limite de palavras. Diferente do histórico,
	// é trabalho do usuário: o arquivo ilegível é guardado à parte antes que a
	// próxima gravação o substitua.
	vocabPath := filepath.Join(dir, "vocabulary.json")

	vocab, err := history.Load(vocabPath, math.MaxInt)
	if err != nil {
		log.Error("vocabulary unreadable, starting empty", "err", err, "backup", vocabPath+".bad")

		if err := os.Rename(vocabPath, vocabPath+".bad"); err != nil {
			return ui.Deps{}, fmt.Errorf("back up unreadable vocabulary: %w", err)
		}
	}

	plat := newPlatform(log)
	cfg.Shortcut = cmp.Or(cfg.Shortcut, plat.defaultShortcut)

	return ui.Deps{
		Log:      log,
		LogLevel: level,
		Assets:   assets,
		Service:  lookup.Service{Dict: dictionaryapi.New(), LLM: llm},
		NewLLM:   NewLLM,
		Player:   plat.player,
		Config:   cfg,
		History:  hist,
		Vocab:    vocab,

		DefaultShortcut: plat.defaultShortcut,
	}, nil
}
