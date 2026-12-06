// Package config lee la configuración del orquestador desde variables de entorno.
package config

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
)

const (
	defaultSimulatorURL   = "http://simulator:8081"
	defaultIssuingURL     = "http://issuing-service:8082"
	defaultRequestTimeout = 8 * time.Second
)

// Config reúne la configuración del orquestador.
type Config struct {
	DatabaseURL string
	HTTPAddr    string

	// Claves de protección de placa y documento (ADR-0007), de 32 bytes cada una.
	FieldEncryptionKey []byte
	SearchHashKey      []byte

	// ChannelAPIKey es la clave que debe presentar el canal de venta en POST /orders.
	ChannelAPIKey string

	// WebhookSecretCurrent firma los avisos de la pasarela; WebhookSecretPrevious,
	// si existe, también se acepta mientras dura una rotación.
	WebhookSecretCurrent  string
	WebhookSecretPrevious string

	// QuoterURL y PSPURL son las direcciones base del cotizador y de la pasarela.
	QuoterURL string
	PSPURL    string

	// IssuingURL es la dirección base del servicio de emisión, al que llama el relay del outbox.
	IssuingURL string

	// RequestTimeout es el tope total de POST /orders para cotizar y crear el pago.
	RequestTimeout time.Duration
}

// Load lee las variables de entorno. Son obligatorias DATABASE_URL,
// FIELD_ENCRYPTION_KEY, SEARCH_HASH_KEY, CHANNEL_API_KEY y WEBHOOK_SECRET_CURRENT. SIMULATOR_URL
// (por defecto http://simulator:8081) es la dirección por defecto de QUOTER_URL y PSP_URL;
// ISSUING_URL (por defecto http://issuing-service:8082) es la del servicio de emisión.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		HTTPAddr:       os.Getenv("HTTP_ADDR"),
		ChannelAPIKey:  os.Getenv("CHANNEL_API_KEY"),
		RequestTimeout: defaultRequestTimeout,

		WebhookSecretCurrent:  os.Getenv("WEBHOOK_SECRET_CURRENT"),
		WebhookSecretPrevious: os.Getenv("WEBHOOK_SECRET_PREVIOUS"),
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL es obligatoria")
	}
	if cfg.ChannelAPIKey == "" {
		return Config{}, errors.New("config: CHANNEL_API_KEY es obligatoria")
	}
	if cfg.WebhookSecretCurrent == "" {
		return Config{}, errors.New("config: WEBHOOK_SECRET_CURRENT es obligatoria")
	}

	var err error
	if cfg.FieldEncryptionKey, err = key("FIELD_ENCRYPTION_KEY"); err != nil {
		return Config{}, err
	}
	if cfg.SearchHashKey, err = key("SEARCH_HASH_KEY"); err != nil {
		return Config{}, err
	}

	simulator := envOr("SIMULATOR_URL", defaultSimulatorURL)
	cfg.QuoterURL = envOr("QUOTER_URL", simulator)
	cfg.PSPURL = envOr("PSP_URL", simulator)
	cfg.IssuingURL = envOr("ISSUING_URL", defaultIssuingURL)

	if raw := os.Getenv("REQUEST_TIMEOUT"); raw != "" {
		if cfg.RequestTimeout, err = time.ParseDuration(raw); err != nil || cfg.RequestTimeout <= 0 {
			return Config{}, fmt.Errorf("config: REQUEST_TIMEOUT debe ser una duración positiva, por ejemplo 8s")
		}
	}
	return cfg, nil
}

func key(name string) ([]byte, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return nil, fmt.Errorf("config: %s es obligatoria (openssl rand -base64 32)", name)
	}
	k, err := crypto.ParseKey(raw)
	if err != nil {
		return nil, fmt.Errorf("config: %s: %w", name, err)
	}
	return k, nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
