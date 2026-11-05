// Package mediakey pauses whatever is playing while the overlay is open, using
// the OS media play/pause key, so it works for browsers and native players alike.
package mediakey

import "sync"

// Controller remembers whether it paused playback, so it only resumes what it paused.
type Controller struct {
	isPlaying func() bool // is any app producing sound right now?
	toggle    func()      // press the play/pause media key

	mu     sync.Mutex
	paused bool
}

// PauseIfPlaying pauses playback when something is playing. The media key is a
// toggle, so pressing it while nothing plays would start playback instead.
func (c *Controller) PauseIfPlaying() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.paused && c.isPlaying() {
		c.toggle()
		c.paused = true
	}
}

// Resume restarts playback only if PauseIfPlaying paused it.
func (c *Controller) Resume() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.paused {
		c.toggle()
		c.paused = false
	}
}
