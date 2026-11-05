package config

import (
	"log/slog"
	"os"
	"path/filepath"

	"translator-overlay/internal/jsonfile"
	"translator-overlay/internal/lookup"
)

// Config is edited from the overlay's settings view and saved as JSON.
// Launch at login isn't here: the OS registration is the source of truth.
type Config struct {
	UILang        lookup.Lang   `json:"uiLang"` // idioma da interface
	Theme         Theme         `json:"theme"`
	ExplainLang   lookup.Lang   `json:"explainLang"`
	ExplainLength lookup.Length `json:"explainLength"`
	Shortcut      string        `json:"shortcut,omitempty"`
	Dictionary    bool          `json:"dictionary"` // dictionaryapi.dev lookup
	AIEnabled     bool          `json:"aiEnabled"`  // AI explanation
	AI            AI            `json:"ai"`
	// Vai e volta do JSON como "DEBUG", "INFO", "WARN" ou "ERROR"; o zero é INFO,
	// então arquivos antigos sem o campo continuam em INFO.
	LogLevel    slog.Level `json:"logLevel"`
	HistorySize int        `json:"historySize"` // palavras guardadas, de MinHistorySize a MaxHistorySize
}

// Limites do histórico; o index.html repete os dois no campo da tela de ajustes.
const (
	MinHistorySize = 1
	MaxHistorySize = 50
)

// Theme é a aparência da interface; ThemeSystem segue o macOS.
type Theme string

const (
	ThemeSystem Theme = "system"
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
)

// Provider escolhe o adapter de IA; NewLLM, em internal/bootstrap, monta cada um.
type Provider string

const (
	ProviderOllama           Provider = "ollama"
	ProviderOpenAI           Provider = "openai"
	ProviderOpenAICompatible Provider = "openai-compatible"
	ProviderAnthropic        Provider = "anthropic"
)

// ProviderDefaults vale para o campo deixado vazio. A tela de ajustes recebe
// a mesma tabela e mostra os valores como placeholder.
var ProviderDefaults = map[Provider]AI{
	ProviderOllama:    {Model: "gemma3:4b", BaseURL: "http://localhost:11434/v1"},
	ProviderOpenAI:    {BaseURL: "https://api.openai.com/v1"},
	ProviderAnthropic: {Model: "claude-haiku-5-5"},
}

// AI selects the LLM adapter; see NewLLM in internal/bootstrap for the providers.
type AI struct {
	Provider Provider `json:"provider,omitempty"`
	Model    string   `json:"model,omitempty"`
	BaseURL  string   `json:"baseURL,omitempty"`
	APIKey   string   `json:"apiKey,omitempty"`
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
	return Config{
		UILang: lookup.LangEN, Theme: ThemeSystem, ExplainLang: lookup.LangPT, ExplainLength: lookup.LengthLong,
		Dictionary: true, AIEnabled: true, AI: AI{Provider: ProviderOllama}, HistorySize: 10,
	}
}

// Load returns Default when no file exists yet; fields missing from the file keep their defaults.
func Load() (Config, error) {
	c := Default()

	p, err := Path()
	if err != nil {
		return c, err
	}

	return c, jsonfile.Read(p, &c)
}

// Save writes the config owner-only, since it may hold an API key.
func (c Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}

	return jsonfile.Write(p, c)
}
