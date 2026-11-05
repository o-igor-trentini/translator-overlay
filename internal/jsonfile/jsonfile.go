// Package jsonfile lê e grava os arquivos JSON do app (config e histórico).
package jsonfile

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Read preenche v com o conteúdo de path. Arquivo inexistente não é erro e
// deixa v como está, para quem chama já ter posto os valores padrão.
func Read(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	return json.Unmarshal(b, v)
}

// Write grava v só para o dono, porque a config pode ter uma chave de API.
func Write(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	b, err := json.Marshal(v)
	if err != nil {
		return err
	}

	return os.WriteFile(path, b, 0o600)
}
