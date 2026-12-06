package chaos

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/maomauro/policy-sale/simulator/internal/httpx"
)

// Register publica el panel de caos: GET /chaos, POST /chaos y POST /chaos/reset.
func (s *Store) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /chaos", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, s.Get())
	})
	mux.HandleFunc("POST /chaos", s.update)
	mux.HandleFunc("POST /chaos/reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		s.logChange("caos: configuración restablecida", s.Get())
		httpx.WriteJSON(w, http.StatusOK, s.Get())
	})
}

// update fusiona lo enviado con la configuración vigente: lo que no se envía no cambia.
func (s *Store) update(w http.ResponseWriter, r *http.Request) {
	cfg := s.Get()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_CHAOS", err.Error())
		return
	}
	if err := cfg.Validate(); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "INVALID_CHAOS", err.Error())
		return
	}
	s.Set(cfg)
	s.logChange("caos: configuración cambiada", cfg)
	httpx.WriteJSON(w, http.StatusOK, cfg)
}
