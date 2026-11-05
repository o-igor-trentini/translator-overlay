package config

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

// Config is edited from the overlay's settings view and saved as JSON.
// Launch at login isn't here: the OS registration is the source of truth.
type Config struct {
	ExplainLang   string `json:"explainLang"`   // "pt" or "en"
	ExplainLength string `json:"explainLength"` // "short" or "long"
	Shortcut      string `json:"shortcut,omitempty"`
	Dictionary    bool   `json:"dictionary"` // dictionaryapi.dev lookup
	AIEnabled     bool   `json:"aiEnabled"`  // AI explanation
	AI            AI     `json:"ai"`
	// Vai e volta do JSON como "DEBUG", "INFO", "WARN" ou "ERROR"; o zero é INFO,
	// então arquivos antigos sem o campo continuam em INFO.
	LogLevel    slog.Level `json:"logLevel"`
	HistorySize int        `json:"historySize"` // palavras guardadas no histórico, de 1 a 50
}

// AI selects the LLM adapter; see NewLLM in internal/bootstrap for the providers.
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

// Default is the config before the user changes anything.
func Default() Config {
	return Config{ExplainLang: "pt", ExplainLength: "long", Dictionary: true, AIEnabled: true, AI: AI{Provider: "ollama"}, HistorySize: 10}
}

// Load returns Default when no file exists yet; fields missing from the file keep their defaults.
func Load() (Config, error) {
	c := Default()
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
