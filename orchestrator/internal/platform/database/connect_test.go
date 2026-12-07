package database

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestConnect_UnaURLInvalidaFallaAlAbrirElPool(t *testing.T) {
	_, err := Connect(context.Background(), "postgres://u:p@localhost:abc/db", time.Second)
	if err == nil {
		t.Fatal("esperaba un error")
	}
	if !strings.Contains(err.Error(), "abrir pool") {
		t.Fatalf("error = %v", err)
	}
}

func TestConnect_SinBaseDevuelveErrorAlAgotarseLaEspera(t *testing.T) {
	// El puerto 1 no tiene nada escuchando: la conexión se rechaza de inmediato.
	_, err := Connect(context.Background(), "postgres://u:p@127.0.0.1:1/db?sslmode=disable", 300*time.Millisecond)
	if err == nil {
		t.Fatal("esperaba un error")
	}
	if !strings.Contains(err.Error(), "no responde") {
		t.Fatalf("error = %v", err)
	}
}

func TestConnect_UnContextoCanceladoCortaLaEspera(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	inicio := time.Now()
	_, err := Connect(ctx, "postgres://u:p@127.0.0.1:1/db?sslmode=disable", time.Minute)
	if err == nil {
		t.Fatal("esperaba un error")
	}
	if time.Since(inicio) > 10*time.Second {
		t.Fatalf("tardó %v: no respetó la cancelación", time.Since(inicio))
	}
}

// Prueba de integración: necesita TEST_DATABASE_URL.
func TestConnect_ConUnaBaseVivaDevuelveUnPoolQueResponde(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL no definida")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := Connect(ctx, url, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}
