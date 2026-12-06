// Package observability agrupa lo necesario para operar el servicio (salud, y
// más adelante logs y métricas).
package observability

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Pinger comprueba que una dependencia responde (la base de datos).
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler responde 200 si la dependencia responde y 503 si no.
func HealthHandler(db Pinger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		status, body := http.StatusOK, map[string]string{"status": "ok"}
		if err := db.Ping(ctx); err != nil {
			status, body = http.StatusServiceUnavailable, map[string]string{"status": "unavailable"}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
}
