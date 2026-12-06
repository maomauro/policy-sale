package application

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/domain"
)

type fakeStore struct {
	ops map[string]Operator
	err error
}

func (f *fakeStore) FindByUsername(_ context.Context, username string) (Operator, bool, error) {
	if f.err != nil {
		return Operator{}, false, f.err
	}
	op, ok := f.ops[username]
	return op, ok, nil
}

func (f *fakeStore) Upsert(_ context.Context, username, hash string) error {
	if f.ops == nil {
		f.ops = map[string]Operator{}
	}
	f.ops[username] = Operator{ID: "id-" + username, Username: username, CredentialHash: hash}
	return nil
}

var t0 = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func newService(t *testing.T) (*AuthService, *fakeStore, *time.Time) {
	t.Helper()
	store := &fakeStore{}
	signer, err := domain.NewTokenSigner(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewAuthService(store, signer, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	clock := t0
	svc.now = func() time.Time { return clock }
	// El operador se guarda con pocas vueltas de PBKDF2 para que las pruebas no tarden; Seed se
	// prueba aparte con el costo real.
	if err := store.Upsert(context.Background(), "ana", mustHash(t, "clave-de-ana")); err != nil {
		t.Fatal(err)
	}
	return svc, store, &clock
}

func TestLogin_ConCredencialCorrectaEmiteUnTokenQueVenceEnUnaHora(t *testing.T) {
	svc, _, _ := newService(t)
	s, err := svc.Login(context.Background(), "ana", "clave-de-ana")
	if err != nil {
		t.Fatal(err)
	}
	if s.Operator != "ana" || !s.ExpiresAt.Equal(t0.Add(time.Hour)) || s.Token == "" {
		t.Fatalf("sesión inesperada: %+v", s)
	}
	claims, err := svc.Authenticate(s.Token)
	if err != nil || claims.Username != "ana" || claims.OperatorID != "id-ana" {
		t.Fatalf("el token debe reconocer al operador: %+v err=%v", claims, err)
	}
}

func TestLogin_UsuarioDesconocidoYContraseñaMalaDanElMismoError(t *testing.T) {
	svc, _, _ := newService(t)
	_, errBad := svc.Login(context.Background(), "ana", "otra")
	_, errUnknown := svc.Login(context.Background(), "nadie", "clave-de-ana")
	if !errors.Is(errBad, ErrInvalidCredentials) || !errors.Is(errUnknown, ErrInvalidCredentials) {
		t.Fatalf("ambos deben ser ErrInvalidCredentials: %v / %v", errBad, errUnknown)
	}
}

func TestLogin_ElUsuarioSeNormalizaConEspacios(t *testing.T) {
	svc, _, _ := newService(t)
	if _, err := svc.Login(context.Background(), "  ana ", "clave-de-ana"); err != nil {
		t.Fatalf("los espacios alrededor no cuentan: %v", err)
	}
}

func TestLogin_TrasCincoFallosSeguidosBloqueaUnMinutoYLuegoDeja(t *testing.T) {
	svc, _, clock := newService(t)
	ctx := context.Background()
	for i := 0; i < MaxFailedAttempts; i++ {
		if _, err := svc.Login(ctx, "ana", "mala"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("intento %d: %v", i+1, err)
		}
	}
	var tooMany *TooManyAttemptsError
	// Bloqueado: ni siquiera la contraseña correcta entra.
	if _, err := svc.Login(ctx, "ana", "clave-de-ana"); !errors.As(err, &tooMany) || tooMany.RetryAfter <= 0 || tooMany.RetryAfter > BlockDuration {
		t.Fatalf("debe estar bloqueado: %v", err)
	}
	*clock = clock.Add(BlockDuration)
	if _, err := svc.Login(ctx, "ana", "clave-de-ana"); err != nil {
		t.Fatalf("pasado el minuto debe poder entrar: %v", err)
	}
}

func TestLogin_UnExitoReiniciaLaCuentaDeFallos(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	for round := 0; round < 3; round++ {
		for i := 0; i < MaxFailedAttempts-1; i++ {
			_, _ = svc.Login(ctx, "ana", "mala")
		}
		if _, err := svc.Login(ctx, "ana", "clave-de-ana"); err != nil {
			t.Fatalf("ronda %d: cuatro fallos y un éxito no bloquean: %v", round, err)
		}
	}
}

func TestLogin_ElBloqueoEsPorUsuarioYNoDistingueMayusculas(t *testing.T) {
	svc, store, _ := newService(t)
	_ = store.Upsert(context.Background(), "luis", mustHash(t, "clave-de-luis"))
	ctx := context.Background()
	for i := 0; i < MaxFailedAttempts; i++ {
		_, _ = svc.Login(ctx, "ANA", "mala")
	}
	var tooMany *TooManyAttemptsError
	if _, err := svc.Login(ctx, "ana", "clave-de-ana"); !errors.As(err, &tooMany) {
		t.Fatalf("ANA y ana son el mismo usuario para el bloqueo: %v", err)
	}
	if _, err := svc.Login(ctx, "luis", "clave-de-luis"); err != nil {
		t.Fatalf("otro usuario no se ve afectado: %v", err)
	}
}

func TestLogin_UnFalloDelAlmacenNoSeTomaPorCredencialInvalida(t *testing.T) {
	svc, store, _ := newService(t)
	store.err = errors.New("base caída")
	_, err := svc.Login(context.Background(), "ana", "clave-de-ana")
	if err == nil || errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("debe ser un error del sistema, no de credenciales: %v", err)
	}
}

func TestAuthenticate_RechazaTokensAjenosYVencidos(t *testing.T) {
	svc, _, clock := newService(t)
	s, _ := svc.Login(context.Background(), "ana", "clave-de-ana")
	if _, err := svc.Authenticate("v1.x.y"); !errors.Is(err, domain.ErrInvalidToken) {
		t.Fatalf("token ajeno: %v", err)
	}
	*clock = clock.Add(time.Hour)
	if _, err := svc.Authenticate(s.Token); !errors.Is(err, domain.ErrExpiredToken) {
		t.Fatalf("token vencido: %v", err)
	}
}

func TestSeed_ReemplazaLaCredencialDeUnOperadorExistente(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	if err := svc.Seed(ctx, "ana", "clave-nueva"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "ana", "clave-de-ana"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("la clave vieja ya no sirve: %v", err)
	}
	if _, err := svc.Login(ctx, "ana", "clave-nueva"); err != nil {
		t.Fatalf("la nueva sí: %v", err)
	}
	if err := svc.Seed(ctx, "", "x"); err == nil {
		t.Fatal("sin usuario debe fallar")
	}
	if err := svc.Seed(ctx, "ana", ""); err == nil {
		t.Fatal("sin contraseña debe fallar")
	}
}

func TestSeed_LaContraseñaSeGuardaSoloComoHash(t *testing.T) {
	svc, store, _ := newService(t)
	if err := svc.Seed(context.Background(), "ana", "clave-de-ana"); err != nil {
		t.Fatal(err)
	}
	if h := store.ops["ana"].CredentialHash; h == "" || strings.Contains(h, "clave-de-ana") {
		t.Fatalf("hash inesperado: %q", h)
	}
}

func mustHash(t *testing.T, password string) string {
	t.Helper()
	h, err := domain.HashPasswordRounds(password, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return h
}
