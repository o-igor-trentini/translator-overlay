package mediakey

import "testing"

func TestController(t *testing.T) {
	playing, presses := false, 0
	c := &Controller{isPlaying: func() bool { return playing }, toggle: func() { presses++; playing = !playing }}

	c.PauseIfPlaying() // nothing playing: pressing would start playback
	c.Resume()         // we paused nothing: must not press either
	if presses != 0 || playing {
		t.Fatalf("idle: presses=%d playing=%v", presses, playing)
	}

	playing = true
	c.PauseIfPlaying()
	c.PauseIfPlaying() // opening twice must not unpause
	if presses != 1 || playing {
		t.Fatalf("pause: presses=%d playing=%v", presses, playing)
	}
	c.Resume()
	c.Resume() // Esc then lost focus both hide; resume only once
	if presses != 2 || !playing {
		t.Fatalf("resume: presses=%d playing=%v", presses, playing)
	}
}
