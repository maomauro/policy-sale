// Package config lee la configuración del orquestador desde variables de entorno.
package config

import (
	"errors"
	"os"
)

// Config reúne la configuración mínima para arrancar.
type Config struct {
	DatabaseURL string
	HTTPAddr    string
}

// Load lee las variables de entorno. DATABASE_URL es obligatoria.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		HTTPAddr:    os.Getenv("HTTP_ADDR"),
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL es obligatoria")
	}
	return cfg, nil
}
