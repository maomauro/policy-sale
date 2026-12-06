// Package httpx reúne lo común de los manejadores HTTP del simulador.
package httpx

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// Problem es el cuerpo de error (RFC 9457) que usa todo el sistema.
type Problem struct {
	Title         string `json:"title"`
	Status        int    `json:"status"`
	Code          string `json:"code"`
	Detail        string `json:"detail,omitempty"`
	CorrelationID string `json:"correlationId,omitempty"`
}

// WriteJSON responde con el valor serializado como JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteProblem responde con un error en formato Problem Details.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{
		Title:         http.StatusText(status),
		Status:        status,
		Code:          code,
		Detail:        detail,
		CorrelationID: CorrelationID(r),
	})
}

// Decode lee el cuerpo JSON (máximo 1 MiB) en dst.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("el cuerpo está vacío")
		}
		return err
	}
	return nil
}

// Correlation asegura que cada solicitud y su respuesta lleven X-Correlation-Id.
func Correlation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Correlation-Id")
		if id == "" {
			id = RandomHex(8)
			r.Header.Set("X-Correlation-Id", id)
		}
		w.Header().Set("X-Correlation-Id", id)
		next.ServeHTTP(w, r)
	})
}

// CorrelationID devuelve el identificador de correlación de la solicitud.
func CorrelationID(r *http.Request) string {
	return r.Header.Get("X-Correlation-Id")
}

// RandomHex devuelve n bytes aleatorios en hexadecimal.
func RandomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// StableID deriva de key un identificador que siempre es el mismo: así la
// misma referencia produce el mismo pago, cotización o póliza.
func StableID(prefix, key string) string {
	sum := sha256.Sum256([]byte(key))
	return prefix + hex.EncodeToString(sum[:6])
}
