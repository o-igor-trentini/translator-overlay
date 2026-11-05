//go:build !darwin

package mediakey

// New returns a Controller that never pauses: only macOS is implemented so far.
// Linux can use MPRIS over D-Bus; Windows, the media key via SendInput.
func New() *Controller {
	return &Controller{isPlaying: func() bool { return false }, toggle: func() {}}
}
