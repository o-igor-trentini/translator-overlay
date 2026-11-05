package bootstrap

import (
	"log/slog"
	"os"
)

// newLogger junta todas as saídas de log. Para gravar também em arquivo ou
// SQLite, acrescente o slog.Handler correspondente na lista.
func newLogger() *slog.Logger {
	return slog.New(slog.NewMultiHandler(
		slog.NewTextHandler(os.Stdout, nil),
	))
}
