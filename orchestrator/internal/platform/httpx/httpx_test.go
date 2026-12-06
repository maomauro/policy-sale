package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func echoID(t *testing.T, header string, set bool) (seen, sent string) {
	t.Helper()
	h := Correlation(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = CorrelationID(r)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if set {
		req.Header.Set("X-Correlation-Id", header)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return seen, rec.Header().Get("X-Correlation-Id")
}

func TestCorrelation_ConservaElDelClienteSiEsValido(t *testing.T) {
	for _, id := range []string{"corr-1", "a.b_c-9", strings.Repeat("x", 64)} {
		if seen, sent := echoID(t, id, true); seen != id || sent != id {
			t.Errorf("%q: visto=%q enviado=%q", id, seen, sent)
		}
	}
}

func TestCorrelation_GeneraUnoNuevoSiFaltaOEsInvalido(t *testing.T) {
	for name, id := range map[string]string{
		"falta":           "",
		"demasiado largo": strings.Repeat("x", 65),
		"con espacios":    "corr 1",
		"con símbolos":    "<script>",
		"con salto":       "corr\n1",
		"con acento":      "corrección",
	} {
		set := name != "falta"
		seen, sent := echoID(t, id, set)
		if seen == "" || seen == id && set || sent != seen || len(seen) != 16 {
			t.Errorf("%s: visto=%q enviado=%q", name, seen, sent)
		}
	}
}
