// Package domain reúne las reglas de la sesión del operador de la consola (ADR-0008):
// cómo se guarda una credencial y cómo es el token de sesión.
package domain

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

const (
	passwordScheme = "pbkdf2-sha256"
	saltBytes      = 16
	keyBytes       = 32
	// maxIterations acota el costo de verificar una credencial guardada con otro valor.
	maxIterations = 10_000_000
)

// iterations son las vueltas de PBKDF2-HMAC-SHA256 (OWASP, 2023: 600.000). Es una variable
// solo para que las pruebas puedan bajarla; cada credencial guarda las suyas.
var iterations = 600_000

// HashPassword devuelve la credencial lista para guardar: esquema, vueltas, sal y clave
// derivada, separados por "$". La sal es aleatoria, así que dos hashes de la misma
// contraseña son distintos.
func HashPassword(password string) (string, error) {
	return HashPasswordRounds(password, iterations)
}

// HashPasswordRounds es HashPassword con un número de vueltas dado. Las pruebas de otros
// paquetes lo usan con pocas vueltas para no tardar; el código de la aplicación usa HashPassword.
func HashPasswordRounds(password string, rounds int) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("operations: generar la sal: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, keyBytes)
	if err != nil {
		return "", fmt.Errorf("operations: derivar la clave: %w", err)
	}
	return strings.Join([]string{
		passwordScheme,
		strconv.Itoa(rounds),
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	}, "$"), nil
}

// VerifyPassword indica si la contraseña corresponde a la credencial guardada. Compara en
// tiempo constante; una credencial mal formada nunca coincide.
func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != passwordScheme {
		return false
	}
	rounds, err := strconv.Atoi(parts[1])
	if err != nil || rounds < 1 || rounds > maxIterations {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, rounds, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

var dummy struct {
	once sync.Once
	hash string
}

// SpendVerifyTime hace el mismo trabajo que verificar una credencial real. Se usa cuando el
// usuario no existe, para que responder tome lo mismo que con un usuario que sí existe y la
// respuesta no delate cuáles usuarios hay.
func SpendVerifyTime(password string) {
	dummy.once.Do(func() { dummy.hash, _ = HashPassword("sin-operador") })
	_ = VerifyPassword(dummy.hash, password)
}
