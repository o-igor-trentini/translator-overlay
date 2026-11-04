package config

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

type Config struct {
	ExplainLang string `json:"explainLang,omitempty"` // "pt" or "en"
	Shortcut    string `json:"shortcut,omitempty"`
	AI          AI     `json:"ai,omitzero"`
}

// AI selects the LLM adapter; see newLLM in main.go for the providers.
type AI struct {
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	BaseURL  string `json:"baseURL,omitempty"`
	APIKey   string `json:"apiKey,omitempty"`
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "translator-overlay", "config.json"), nil
}

// Load returns a zero Config when no file exists yet.
func Load() (Config, error) {
	var c Config
	p, err := Path()
	if err != nil {
		return c, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// Save writes the config owner-only, since it may hold an API key.
func (c Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}
