// Command translator-overlay starts the overlay; all wiring lives in internal/bootstrap.
package main

import (
	"embed"
	"log/slog"
	"os"

	"translator-overlay/internal/bootstrap"
)

// Embedded here because go:embed can't reach outside the package directory.
//
//go:embed all:frontend
var assets embed.FS

func main() {
	if err := bootstrap.Run(assets); err != nil {
		slog.Error("app stopped", "err", err)
		os.Exit(1)
	}
}
