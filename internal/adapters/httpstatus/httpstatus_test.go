package httpstatus

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"translator-overlay/internal/lookup"
)

func TestKind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		code int
		want error
	}{
		{"not found", http.StatusNotFound, lookup.ErrModelNotFound},
		{"unauthorized", http.StatusUnauthorized, lookup.ErrAuth},
		{"forbidden", http.StatusForbidden, lookup.ErrAuth},
		{"rate limited", http.StatusTooManyRequests, lookup.ErrRateLimited},
		{"server error", http.StatusBadGateway, lookup.ErrUnavailable},
		{"overloaded", 529, lookup.ErrUnavailable},
		{"bad request", http.StatusBadRequest, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, Kind(tt.code))
		})
	}
}
