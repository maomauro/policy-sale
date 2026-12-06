package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/operations/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
)

var exp = time.Date(2026, 12, 6, 13, 0, 0, 0, time.UTC)

type fakeAuth struct {
	loginErr error
	calls    int
}

func (f *fakeAuth) Login(_ context.Context, username, password string) (application.Session, error) {
	f.calls++
	if f.loginErr != nil {
		return application.Session{}, f.loginErr
	}
	if username != "ana" || password != "clave" {
		return application.Session{}, application.ErrInvalidCredentials
	}
	return application.Session{Token: "tok-ana", ExpiresAt: exp, Operator: "ana"}, nil
}

func (f *fakeAuth) Authenticate(token string) (domain.Claims, error) {
	if token == "tok-ana" {
		return domain.Claims{OperatorID: "id-ana", Username: "ana", ExpiresAt: exp}, nil
	}
	return domain.Claims{}, domain.ErrInvalidToken
}

func newMux(a *fakeAuth) http.Handler {
	mux := http.NewServeMux()
	New(a, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	return httpx.Correlation(mux)
}

func do(h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type problem struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("cuerpo no es JSON: %q", rec.Body.String())
	}
}

func TestLogin_Exitoso(t *testing.T) {
	rec := do(newMux(&fakeAuth{}), "POST", "/auth/login", `{"username":"ana","password":"clave"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var out struct {
		Token, Operator string
		ExpiresAt       time.Time
	}
	decode(t, rec, &out)
	if out.Token != "tok-ana" || out.Operator != "ana" || !out.ExpiresAt.Equal(exp) {
		t.Fatalf("respuesta inesperada: %+v", out)
	}
}

func TestLogin_CredencialIncorrectaDa401SinDecirCualFallo(t *testing.T) {
	for name, body := range map[string]string{
		"contraseña mala":     `{"username":"ana","password":"mala"}`,
		"usuario desconocido": `{"username":"nadie","password":"clave"}`,
	} {
		t.Run(name, func(t *testing.T) {
			rec := do(newMux(&fakeAuth{}), "POST", "/auth/login", body, nil)
			var p problem
			decode(t, rec, &p)
			if rec.Code != http.StatusUnauthorized || p.Code != "INVALID_CREDENTIALS" {
				t.Fatalf("status=%d code=%s", rec.Code, p.Code)
			}
			if strings.Contains(rec.Body.String(), "clave") || strings.Contains(rec.Body.String(), "mala") {
				t.Fatalf("la respuesta no debe repetir la contraseña: %s", rec.Body)
			}
		})
	}
}

func TestLogin_CuerpoInvalidoDa400SinLlamarAlServicio(t *testing.T) {
	for name, body := range map[string]string{
		"vacío":                ``,
		"no es JSON":           `{{`,
		"sin usuario":          `{"password":"x"}`,
		"usuario en blanco":    `{"username":"  ","password":"x"}`,
		"sin contraseña":       `{"username":"ana"}`,
		"campo desconocido":    `{"username":"ana","password":"x","rol":"admin"}`,
		"usuario muy largo":    `{"username":"` + strings.Repeat("a", 101) + `","password":"x"}`,
		"contraseña muy larga": `{"username":"ana","password":"` + strings.Repeat("a", 1025) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeAuth{}
			rec := do(newMux(f), "POST", "/auth/login", body, nil)
			var p problem
			decode(t, rec, &p)
			if rec.Code != http.StatusBadRequest || p.Code != "INVALID_REQUEST" || f.calls != 0 {
				t.Fatalf("status=%d code=%s llamadas=%d", rec.Code, p.Code, f.calls)
			}
		})
	}
}

func TestLogin_BloqueoDa429ConRetryAfter(t *testing.T) {
	f := &fakeAuth{loginErr: &application.TooManyAttemptsError{RetryAfter: 42 * time.Second}}
	rec := do(newMux(f), "POST", "/auth/login", `{"username":"ana","password":"clave"}`, nil)
	var p problem
	decode(t, rec, &p)
	if rec.Code != http.StatusTooManyRequests || p.Code != "TOO_MANY_ATTEMPTS" || rec.Header().Get("Retry-After") != "43" {
		t.Fatalf("status=%d code=%s retry-after=%q", rec.Code, p.Code, rec.Header().Get("Retry-After"))
	}
}

func TestLogin_FalloInternoDa500SinFiltrarElError(t *testing.T) {
	f := &fakeAuth{loginErr: errors.New("conexión a postgres://usuario:secreto@db")}
	rec := do(newMux(f), "POST", "/auth/login", `{"username":"ana","password":"clave"}`, nil)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secreto") {
		t.Fatalf("status=%d cuerpo=%s", rec.Code, rec.Body)
	}
}

func TestSession_ConTokenValidoDevuelveAlOperador(t *testing.T) {
	rec := do(newMux(&fakeAuth{}), "GET", "/auth/session", "", map[string]string{"Authorization": "Bearer tok-ana"})
	var out struct {
		Operator  string
		ExpiresAt time.Time
	}
	decode(t, rec, &out)
	if rec.Code != http.StatusOK || out.Operator != "ana" || !out.ExpiresAt.Equal(exp) {
		t.Fatalf("status=%d %+v", rec.Code, out)
	}
}

func TestRequire_SinTokenOConTokenInvalidoDa401(t *testing.T) {
	for name, h := range map[string]map[string]string{
		"sin cabecera":    nil,
		"sin Bearer":      {"Authorization": "tok-ana"},
		"Bearer vacío":    {"Authorization": "Bearer "},
		"token inválido":  {"Authorization": "Bearer otro"},
		"X-Operator solo": {"X-Operator": "ana"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := do(newMux(&fakeAuth{}), "GET", "/auth/session", "", h)
			var p problem
			decode(t, rec, &p)
			if rec.Code != http.StatusUnauthorized || p.Code != "INVALID_SESSION" || rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("status=%d code=%s", rec.Code, p.Code)
			}
		})
	}
}

func TestRequire_ElOperadorSaleDelTokenYNoDeLaCabeceraXOperator(t *testing.T) {
	h := New(&fakeAuth{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var seen Operator
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = OperatorFrom(r.Context())
	})
	req := httptest.NewRequest("GET", "/x", nil)
	req.Header.Set("Authorization", "Bearer tok-ana")
	req.Header.Set("X-Operator", "intruso")
	h.Require(next).ServeHTTP(httptest.NewRecorder(), req)
	if seen.Username != "ana" || seen.ID != "id-ana" {
		t.Fatalf("el operador debe ser el del token: %+v", seen)
	}
	if _, ok := OperatorFrom(context.Background()); ok {
		t.Fatal("sin Require no hay operador en el contexto")
	}
}
