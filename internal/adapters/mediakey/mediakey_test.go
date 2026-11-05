package mediakey

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestController(t *testing.T) {
	tests := []struct {
		name        string
		playing     bool
		actions     func(c *Controller)
		wantPresses int
		wantPlaying bool
	}{
		{
			name:    "idle: neither pause nor resume presses the key",
			playing: false,
			actions: func(c *Controller) {
				c.PauseIfPlaying() // nothing playing: pressing would start playback
				c.Resume()         // we paused nothing: must not press either
			},
			wantPresses: 0,
			wantPlaying: false,
		},
		{
			name:    "opening twice pauses once",
			playing: true,
			actions: func(c *Controller) {
				c.PauseIfPlaying()
				c.PauseIfPlaying() // must not unpause
			},
			wantPresses: 1,
			wantPlaying: false,
		},
		{
			name:    "hiding twice resumes once",
			playing: true,
			actions: func(c *Controller) {
				c.PauseIfPlaying()
				c.Resume()
				c.Resume() // Esc then lost focus both hide
			},
			wantPresses: 2,
			wantPlaying: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			playing, presses := tt.playing, 0
			c := &Controller{isPlaying: func() bool { return playing }, toggle: func() { presses++; playing = !playing }}

			tt.actions(c)

			assert.Equal(t, tt.wantPresses, presses, "presses")
			assert.Equal(t, tt.wantPlaying, playing, "playing")
		})
	}
}
