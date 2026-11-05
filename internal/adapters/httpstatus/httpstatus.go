// Package httpstatus traduz status HTTP para os tipos de erro do lookup,
// para todos os adapters classificarem as falhas do mesmo jeito.
package httpstatus

import (
	"net/http"

	"translator-overlay/internal/lookup"
)

// Kind devolve o tipo de erro do lookup para code, ou nil quando nenhum serve.
func Kind(code int) error {
	switch {
	case code == http.StatusNotFound:
		return lookup.ErrModelNotFound
	case code == http.StatusUnauthorized, code == http.StatusForbidden:
		return lookup.ErrAuth
	case code == http.StatusTooManyRequests:
		return lookup.ErrRateLimited
	case code >= http.StatusInternalServerError: // inclui 529, API da Anthropic sobrecarregada
		return lookup.ErrUnavailable
	}

	return nil
}
