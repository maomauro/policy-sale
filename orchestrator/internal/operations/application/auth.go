// Package application tiene el caso de uso de la sesión del operador (ADR-0008): verificar la
// credencial, emitir el token y reconocerlo en las siguientes llamadas.
package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/operations/domain"
)

const (
	// MaxFailedAttempts son los intentos fallidos seguidos tras los cuales se bloquea el usuario.
	MaxFailedAttempts = 5
	// BlockDuration es lo que dura ese bloqueo.
	BlockDuration = time.Minute

	attemptMemory = 15 * time.Minute
	maxTracked    = 10_000
)

// ErrInvalidCredentials se devuelve igual para un usuario que no existe y para una contraseña
// equivocada: la respuesta no dice cuál de las dos falló.
var ErrInvalidCredentials = errors.New("operations: usuario o credencial inválidos")

// TooManyAttemptsError indica que el usuario está bloqueado por intentos fallidos seguidos.
type TooManyAttemptsError struct {
	RetryAfter time.Duration
}

func (e *TooManyAttemptsError) Error() string {
	return fmt.Sprintf("operations: demasiados intentos fallidos; reintentar en %s", e.RetryAfter.Round(time.Second))
}

// Operator es un operador guardado.
type Operator struct {
	ID             string
	Username       string
	CredentialHash string
}

// Store es el almacén de operadores.
type Store interface {
	FindByUsername(ctx context.Context, username string) (Operator, bool, error)
	// Upsert crea el operador o reemplaza su credencial si ya existe.
	Upsert(ctx context.Context, username, credentialHash string) error
}

// Session es lo que recibe quien inicia sesión.
type Session struct {
	Token     string
	ExpiresAt time.Time
	Operator  string
}

// AuthService inicia sesiones y reconoce sus tokens.
type AuthService struct {
	store   Store
	signer  *domain.TokenSigner
	ttl     time.Duration
	limiter *limiter
	log     *slog.Logger
	now     func() time.Time
}

// NewAuthService crea el servicio. ttl es lo que dura cada token.
func NewAuthService(store Store, signer *domain.TokenSigner, ttl time.Duration, log *slog.Logger) *AuthService {
	return &AuthService{store: store, signer: signer, ttl: ttl, limiter: newLimiter(), log: log, now: time.Now}
}

func normalize(username string) string { return strings.TrimSpace(username) }

// Login verifica la credencial y emite el token de la sesión.
func (s *AuthService) Login(ctx context.Context, username, password string) (Session, error) {
	username = normalize(username)
	key := strings.ToLower(username)
	now := s.now()

	if wait := s.limiter.blockedFor(key, now); wait > 0 {
		return Session{}, &TooManyAttemptsError{RetryAfter: wait}
	}

	op, found, err := s.store.FindByUsername(ctx, username)
	if err != nil {
		return Session{}, fmt.Errorf("operations: buscar el operador: %w", err)
	}
	valid := false
	if found {
		valid = domain.VerifyPassword(op.CredentialHash, password)
	} else {
		domain.SpendVerifyTime(password)
	}
	if !valid {
		s.limiter.fail(key, now)
		return Session{}, ErrInvalidCredentials
	}

	s.limiter.reset(key)
	exp := now.Add(s.ttl)
	token := s.signer.Issue(domain.Claims{OperatorID: op.ID, Username: op.Username, ExpiresAt: exp})
	return Session{Token: token, ExpiresAt: exp, Operator: op.Username}, nil
}

// Authenticate reconoce un token: devuelve el operador que lo emitió, o un error si la firma
// no corresponde o ya venció. El operador sale siempre del token, nunca de lo que envíe el cliente.
func (s *AuthService) Authenticate(token string) (domain.Claims, error) {
	return s.signer.Verify(token, s.now())
}

// Seed crea el operador de uso local, o reemplaza su credencial si ya existe, de modo que
// cambiar la contraseña en el entorno basta para rotarla.
func (s *AuthService) Seed(ctx context.Context, username, password string) error {
	username = normalize(username)
	if username == "" || password == "" {
		return errors.New("operations: el operador sembrado necesita usuario y contraseña")
	}
	hash, err := domain.HashPassword(password)
	if err != nil {
		return err
	}
	if err := s.store.Upsert(ctx, username, hash); err != nil {
		return fmt.Errorf("operations: sembrar el operador: %w", err)
	}
	s.log.Info("operador sembrado", "username", username)
	return nil
}

// limiter cuenta los intentos fallidos seguidos por usuario, en memoria. Tras MaxFailedAttempts
// bloquea el usuario por BlockDuration. Es una defensa mínima contra adivinar contraseñas; con
// varias réplicas del orquestador cada una cuenta por su lado.
type limiter struct {
	mu      sync.Mutex
	entries map[string]*attempts
}

type attempts struct {
	fails        int
	lastFail     time.Time
	blockedUntil time.Time
}

func newLimiter() *limiter { return &limiter{entries: map[string]*attempts{}} }

func (l *limiter) blockedFor(key string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.entries[key]; ok && now.Before(e.blockedUntil) {
		return e.blockedUntil.Sub(now)
	}
	return 0
}

func (l *limiter) fail(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= maxTracked {
			l.prune(now)
			if len(l.entries) >= maxTracked {
				return // no se sigue la pista de más usuarios; el límite de memoria manda
			}
		}
		e = &attempts{}
		l.entries[key] = e
	}
	if now.Sub(e.lastFail) > attemptMemory {
		e.fails = 0
	}
	e.fails++
	e.lastFail = now
	if e.fails >= MaxFailedAttempts {
		e.blockedUntil = now.Add(BlockDuration)
		e.fails = 0
	}
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// prune descarta los usuarios sin bloqueo vigente cuyo último fallo ya es viejo.
func (l *limiter) prune(now time.Time) {
	for k, e := range l.entries {
		if !now.Before(e.blockedUntil) && now.Sub(e.lastFail) > attemptMemory {
			delete(l.entries, k)
		}
	}
}
