package config

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func b64(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

// setValid deja un entorno completo y válido; cada prueba cambia lo que necesita.
func setValid(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("FIELD_ENCRYPTION_KEY", b64(1))
	t.Setenv("SEARCH_HASH_KEY", b64(2))
	t.Setenv("CHANNEL_API_KEY", "canal-secreto")
	t.Setenv("ISSUING_API_KEY", "emision-secreta")
	t.Setenv("WEBHOOK_SECRET_CURRENT", "secreto-actual")
	t.Setenv("WEBHOOK_SECRET_PREVIOUS", "")
	t.Setenv("SIMULATOR_URL", "")
	t.Setenv("QUOTER_URL", "")
	t.Setenv("PSP_URL", "")
	t.Setenv("ISSUING_URL", "")
	t.Setenv("REQUEST_TIMEOUT", "")
	t.Setenv("CONSOLE_SESSION_SECRET", strings.Repeat("s", 32))
	t.Setenv("CONSOLE_SESSION_TTL", "")
	t.Setenv("SEED_OPERATOR_USERNAME", "")
	t.Setenv("SEED_OPERATOR_PASSWORD", "")
	t.Setenv("RECONCILIATION_INTERVAL", "")
	t.Setenv("RECONCILIATION_STUCK_AFTER", "")
}

func TestLoad_ValoresPorDefecto(t *testing.T) {
	setValid(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.RequestTimeout != 8*time.Second ||
		cfg.QuoterURL != "http://simulator:8081" || cfg.PSPURL != "http://simulator:8081" ||
		cfg.ChannelAPIKey != "canal-secreto" || len(cfg.FieldEncryptionKey) != 32 || len(cfg.SearchHashKey) != 32 {
		t.Fatalf("configuración inesperada: %+v", cfg)
	}
}

func TestLoad_LaDireccionDelServicioDeEmisionTieneValorPorDefectoYSePuedeCambiar(t *testing.T) {
	setValid(t)
	cfg, err := Load()
	if err != nil || cfg.IssuingURL != "http://issuing-service:8082" {
		t.Fatalf("por defecto: %q err=%v", cfg.IssuingURL, err)
	}
	t.Setenv("ISSUING_URL", "http://emision:9000")
	if cfg, err = Load(); err != nil || cfg.IssuingURL != "http://emision:9000" {
		t.Fatalf("sobrescrita: %q err=%v", cfg.IssuingURL, err)
	}
}

func TestLoad_SobrescribeDirecciones(t *testing.T) {
	setValid(t)
	t.Setenv("SIMULATOR_URL", "http://sim:1")
	t.Setenv("PSP_URL", "http://psp:2")
	t.Setenv("REQUEST_TIMEOUT", "3s")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QuoterURL != "http://sim:1" || cfg.PSPURL != "http://psp:2" || cfg.RequestTimeout != 3*time.Second {
		t.Fatalf("configuración inesperada: %+v", cfg)
	}
}

func TestLoad_RechazaLoObligatorioOInvalido(t *testing.T) {
	for name, env := range map[string][2]string{
		"sin DATABASE_URL":            {"DATABASE_URL", ""},
		"sin CHANNEL_API_KEY":         {"CHANNEL_API_KEY", ""},
		"sin ISSUING_API_KEY":         {"ISSUING_API_KEY", ""},
		"sin WEBHOOK_SECRET_CURRENT":  {"WEBHOOK_SECRET_CURRENT", ""},
		"sin FIELD_ENCRYPTION":        {"FIELD_ENCRYPTION_KEY", ""},
		"sin SEARCH_HASH_KEY":         {"SEARCH_HASH_KEY", ""},
		"clave que no es base64":      {"FIELD_ENCRYPTION_KEY", "###"},
		"clave de largo erróneo":      {"SEARCH_HASH_KEY", "AAAA"},
		"tope que no es duración":     {"REQUEST_TIMEOUT", "ocho"},
		"tope en cero":                {"REQUEST_TIMEOUT", "0s"},
		"sin CONSOLE_SESSION_SECRET":  {"CONSOLE_SESSION_SECRET", ""},
		"secreto de sesión corto":     {"CONSOLE_SESSION_SECRET", "corto"},
		"vigencia que no es duración": {"CONSOLE_SESSION_TTL", "una hora"},
		"vigencia en cero":            {"CONSOLE_SESSION_TTL", "0s"},
		"operador sin contraseña":     {"SEED_OPERATOR_USERNAME", "operador"},
	} {
		t.Run(name, func(t *testing.T) {
			setValid(t)
			t.Setenv(env[0], env[1])
			if _, err := Load(); err == nil {
				t.Fatal("se esperaba un error")
			}
		})
	}
}

func TestLoad_LeeLosSecretosDelWebhook(t *testing.T) {
	setValid(t)
	cfg, err := Load()
	if err != nil || cfg.WebhookSecretCurrent != "secreto-actual" || cfg.WebhookSecretPrevious != "" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	t.Setenv("WEBHOOK_SECRET_PREVIOUS", "secreto-viejo")
	if cfg, err = Load(); err != nil || cfg.WebhookSecretPrevious != "secreto-viejo" {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
}

func TestLoad_SesionDeLaConsola(t *testing.T) {
	setValid(t)
	cfg, err := Load()
	if err != nil || cfg.ConsoleSessionTTL != time.Hour || cfg.SeedOperatorUsername != "" {
		t.Fatalf("por defecto: ttl=%s seed=%q err=%v", cfg.ConsoleSessionTTL, cfg.SeedOperatorUsername, err)
	}
	t.Setenv("CONSOLE_SESSION_TTL", "15m")
	t.Setenv("SEED_OPERATOR_USERNAME", "operador")
	t.Setenv("SEED_OPERATOR_PASSWORD", "clave-local")
	cfg, err = Load()
	if err != nil || cfg.ConsoleSessionTTL != 15*time.Minute || cfg.SeedOperatorUsername != "operador" || cfg.SeedOperatorPassword != "clave-local" {
		t.Fatalf("configurada: %+v err=%v", cfg, err)
	}
}

func TestLoad_ReconciliacionTieneLosValoresDeLaADRYSePuedeAjustar(t *testing.T) {
	setValid(t)
	cfg, err := Load()
	if err != nil || cfg.ReconciliationInterval != 5*time.Minute || cfg.ReconciliationStuckAfter != 30*time.Minute {
		t.Fatalf("por defecto: %+v %v", cfg, err)
	}

	t.Setenv("RECONCILIATION_INTERVAL", "10s")
	t.Setenv("RECONCILIATION_STUCK_AFTER", "1m")
	cfg, err = Load()
	if err != nil || cfg.ReconciliationInterval != 10*time.Second || cfg.ReconciliationStuckAfter != time.Minute {
		t.Fatalf("ajustada: %+v %v", cfg, err)
	}
}

func TestLoad_ReconciliacionRechazaDuracionesInvalidas(t *testing.T) {
	for _, name := range []string{"RECONCILIATION_INTERVAL", "RECONCILIATION_STUCK_AFTER"} {
		for _, bad := range []string{"cinco", "0s", "-1m"} {
			setValid(t)
			t.Setenv(name, bad)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("%s=%q: err = %v", name, bad, err)
			}
		}
	}
}
