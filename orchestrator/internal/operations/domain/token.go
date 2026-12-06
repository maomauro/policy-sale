package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	tokenVersion = "v1"
	// MinSecretLength es el largo mínimo del secreto con el que se firma el token.
	MinSecretLength = 32
)

var (
	// ErrInvalidToken indica un token mal formado o con una firma que no corresponde.
	ErrInvalidToken = errors.New("operations: token inválido")
	// ErrExpiredToken indica un token bien firmado cuyo vencimiento ya pasó.
	ErrExpiredToken = errors.New("operations: token vencido")
)

// Claims es lo que el token afirma: quién es el operador y hasta cuándo vale.
type Claims struct {
	OperatorID string
	Username   string
	ExpiresAt  time.Time
}

type tokenPayload struct {
	Sub string `json:"sub"`
	Usr string `json:"usr"`
	Exp int64  `json:"exp"`
}

// TokenSigner emite y verifica los tokens de sesión (ADR-0008): firmados con HMAC-SHA256,
// sin estado en el servidor y con vencimiento. Formato: v1.<payload>.<firma>, en base64url.
type TokenSigner struct {
	secret []byte
}

// NewTokenSigner crea el firmador. El secreto debe tener al menos MinSecretLength caracteres.
func NewTokenSigner(secret string) (*TokenSigner, error) {
	if len(secret) < MinSecretLength {
		return nil, fmt.Errorf("operations: el secreto de sesión debe tener al menos %d caracteres", MinSecretLength)
	}
	return &TokenSigner{secret: []byte(secret)}, nil
}

func (s *TokenSigner) sign(signed string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signed))
	return mac.Sum(nil)
}

// Issue emite un token para el operador de las claims.
func (s *TokenSigner) Issue(c Claims) string {
	body, _ := json.Marshal(tokenPayload{Sub: c.OperatorID, Usr: c.Username, Exp: c.ExpiresAt.Unix()})
	signed := tokenVersion + "." + base64.RawURLEncoding.EncodeToString(body)
	return signed + "." + base64.RawURLEncoding.EncodeToString(s.sign(signed))
}

// Verify comprueba la firma y el vencimiento (respecto de now) y devuelve las claims.
func (s *TokenSigner) Verify(token string, now time.Time) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != tokenVersion {
		return Claims{}, ErrInvalidToken
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, s.sign(parts[0]+"."+parts[1])) {
		return Claims{}, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var p tokenPayload
	if err := json.Unmarshal(raw, &p); err != nil || p.Sub == "" || p.Usr == "" {
		return Claims{}, ErrInvalidToken
	}
	exp := time.Unix(p.Exp, 0)
	if !now.Before(exp) {
		return Claims{}, ErrExpiredToken
	}
	return Claims{OperatorID: p.Sub, Username: p.Usr, ExpiresAt: exp}, nil
}
