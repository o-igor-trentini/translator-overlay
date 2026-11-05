//go:build !darwin

package bootstrap

// noPlayer never pauses: media control is only implemented on macOS so far.
// Linux can use MPRIS over D-Bus; Windows, the media key via SendInput.
type noPlayer struct{}

func (noPlayer) PauseIfPlaying() {}
func (noPlayer) Resume()         {}

func newPlatform() platform {
	return platform{
		// Alt+Space opens the window menu on Windows and most Linux desktops.
		// ponytail: untested off macOS.
		defaultShortcut: "Ctrl+Shift+Space",
		player:          noPlayer{},
	}
}
