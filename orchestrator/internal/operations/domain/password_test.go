package domain

import (
	"strings"
	"testing"
)

// Las pruebas bajan las vueltas de PBKDF2 para no tardar; el valor real lo fija `iterations`.
func fastIterations(t *testing.T) {
	t.Helper()
	old := iterations
	iterations = 1000
	t.Cleanup(func() { iterations = old })
}

func TestPassword_HashYVerificacion(t *testing.T) {
	fastIterations(t)
	h, err := HashPassword("clave-correcta")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, "clave-correcta") {
		t.Fatal("la contraseña correcta debe verificar")
	}
	if VerifyPassword(h, "clave-incorrecta") || VerifyPassword(h, "") {
		t.Fatal("una contraseña distinta no debe verificar")
	}
}

func TestPassword_ElHashNoContieneLaContraseñaYTrae600milVueltasPorDefecto(t *testing.T) {
	h, err := HashPassword("clave-secreta-123")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h, "clave-secreta-123") {
		t.Fatal("el hash no debe contener la contraseña")
	}
	if !strings.HasPrefix(h, "pbkdf2-sha256$600000$") {
		t.Fatalf("formato inesperado: %.30s", h)
	}
}

func TestPassword_DosHashesDeLaMismaContraseñaSonDistintos(t *testing.T) {
	fastIterations(t)
	a, _ := HashPassword("misma")
	b, _ := HashPassword("misma")
	if a == b {
		t.Fatal("la sal debe ser aleatoria")
	}
}

func TestPassword_UnaCredencialMalFormadaNuncaCoincide(t *testing.T) {
	for name, encoded := range map[string]string{
		"vacía":              "",
		"sin partes":         "pbkdf2-sha256",
		"esquema distinto":   "bcrypt$1000$AAAA$AAAA",
		"vueltas no número":  "pbkdf2-sha256$x$AAAA$AAAA",
		"cero vueltas":       "pbkdf2-sha256$0$AAAA$AAAA",
		"vueltas desmedidas": "pbkdf2-sha256$99999999999$AAAA$AAAA",
		"sal inválida":       "pbkdf2-sha256$1000$***$AAAA",
		"clave vacía":        "pbkdf2-sha256$1000$AAAA$",
	} {
		t.Run(name, func(t *testing.T) {
			if VerifyPassword(encoded, "x") {
				t.Fatal("no debe verificar")
			}
		})
	}
}

func TestPassword_SpendVerifyTimeNoFalla(t *testing.T) {
	fastIterations(t)
	SpendVerifyTime("lo-que-sea")
}
