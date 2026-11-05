package bootstrap

import "translator-overlay/internal/adapters/mediakey"

func newPlatform() platform {
	return platform{
		defaultShortcut: "Option+Space", // Cmd+Shift+Space triggers Siri on macOS 27
		player:          mediakey.New(),
	}
}
