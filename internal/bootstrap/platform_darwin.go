package bootstrap

import (
	"log/slog"

	"translator-overlay/internal/adapters/mediakey"
)

func newPlatform(log *slog.Logger) platform {
	return platform{
		defaultShortcut: "Option+Space", // Cmd+Shift+Space triggers Siri on macOS 27
		player:          mediakey.New(log.With("component", "mediakey")),
	}
}
