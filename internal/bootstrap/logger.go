package bootstrap

import (
	"log/slog"
	"os"
)

// newLogger junta todas as saídas de log. Para gravar também em arquivo ou
// SQLite, acrescente o slog.Handler correspondente na lista, com o mesmo level
// para que o ajuste da tela valha para todas.
func newLogger(level *slog.LevelVar) *slog.Logger {
	return slog.New(slog.NewMultiHandler(
		slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}),
	))
}
