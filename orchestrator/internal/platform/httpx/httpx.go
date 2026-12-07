// Package httpx reúne lo común de las llamadas HTTP del orquestador: el formato
// de error (RFC 9457), el correlation-id y el cliente JSON hacia los terceros.
package httpx

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
)

// maxBody limita lo que se lee de una respuesta de un tercero.
const maxBody = 1 << 20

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

// validCorrelationID limita lo que se acepta del cliente: va a la base y a los logs.
var validCorrelationID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// Correlation asegura que cada solicitud y su respuesta lleven X-Correlation-Id.
// Acepta el del cliente solo si tiene hasta 64 caracteres de [A-Za-z0-9._-]; si
// falta o no cumple, genera uno nuevo.
func Correlation(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Correlation-Id")
		if !validCorrelationID.MatchString(id) {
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

// PostJSON envía in como JSON a url con el correlation-id y devuelve el código
// HTTP y el cuerpo de la respuesta. Un fallo de transporte (conexión, tiempo
// agotado) se devuelve como error; un código 4xx o 5xx no es error aquí.
func PostJSON(ctx context.Context, hc *http.Client, url, correlationID string, in any) (int, []byte, error) {
	return PostJSONWithHeaders(ctx, hc, url, correlationID, nil, in)
}

// PostJSONWithHeaders es PostJSON con cabeceras adicionales, por ejemplo la clave de API de un
// servicio interno. Las cabeceras no se registran en ningún log.
func PostJSONWithHeaders(ctx context.Context, hc *http.Client, url, correlationID string, headers map[string]string, in any) (int, []byte, error) {
	payload, err := json.Marshal(in)
	if err != nil {
		return 0, nil, fmt.Errorf("httpx: serializar la solicitud: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, fmt.Errorf("httpx: crear la solicitud: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if correlationID != "" {
		req.Header.Set("X-Correlation-Id", correlationID)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

// Get hace una solicitud GET a url con el correlation-id y devuelve el código HTTP y el
// cuerpo de la respuesta. Igual que PostJSON, un código 4xx o 5xx no es error aquí.
func Get(ctx context.Context, hc *http.Client, url, correlationID string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("httpx: crear la solicitud: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if correlationID != "" {
		req.Header.Set("X-Correlation-Id", correlationID)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}
