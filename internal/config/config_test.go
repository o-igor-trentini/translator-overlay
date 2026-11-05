package config

import (
	"os"
	"testing"
)

func TestLoadKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)            // macOS
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}

	c, err := Load()
	if err != nil || c != Default() {
		t.Fatalf("no file: got %+v, %v", c, err)
	}

	c.Shortcut, c.Dictionary = "Ctrl+T", false
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got != c {
		t.Fatalf("round trip: got %+v, %v", got, err)
	}

	// An old file with only some fields keeps the defaults for the rest.
	if err := writeRaw(p, `{"shortcut":"Ctrl+T"}`); err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.Shortcut = "Ctrl+T"
	if got, err := Load(); err != nil || got != want {
		t.Fatalf("partial: got %+v, %v", got, err)
	}
}

func writeRaw(p, s string) error { return os.WriteFile(p, []byte(s), 0o600) }
