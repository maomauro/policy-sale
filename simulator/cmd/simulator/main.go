// Command simulator arranca los terceros simulados de policy-sale: cotizador,
// pasarela de pagos y emisor legado, con un panel de caos en /chaos.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maomauro/policy-sale/simulator/internal/chaos"
	"github.com/maomauro/policy-sale/simulator/internal/httpx"
	legacyissuer "github.com/maomauro/policy-sale/simulator/legacy-issuer"
	"github.com/maomauro/policy-sale/simulator/psp"
	"github.com/maomauro/policy-sale/simulator/quoter"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(os.Getenv("HTTP_ADDR")))
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("el simulador terminó con error", "error", err)
		os.Exit(1)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run(log *slog.Logger) error {
	secret := os.Getenv("WEBHOOK_SECRET_CURRENT")
	if secret == "" {
		return errors.New("falta WEBHOOK_SECRET_CURRENT: la pasarela firma los webhooks con ese secreto")
	}
	addr := getenv("HTTP_ADDR", ":8081")
	webhookURL := getenv("WEBHOOK_URL", "http://orchestrator:8080/webhooks/payments")

	// CHAOS_PROFILE=annex-b arranca con los fallos mínimos del Anexo B; vacío es el camino feliz.
	// POST /chaos y /chaos/reset funcionan igual: reset vuelve al camino feliz, no al perfil.
	profile := os.Getenv("CHAOS_PROFILE")
	initial, err := chaos.Profile(profile)
	if err != nil {
		return err
	}
	store := chaos.NewStoreWith(initial)
	store.SetLogger(log)
	if profile != "" {
		log.Info("perfil de caos activo", "profile", profile, "config", initial)
	}
	notifier := &psp.Notifier{
		URL:     webhookURL,
		Secret:  secret,
		Client:  &http.Client{Timeout: 5 * time.Second},
		Log:     log,
		Retries: 5,
		Backoff: 500 * time.Millisecond,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	store.Register(mux)
	(&quoter.Handler{Chaos: store}).Register(mux)
	psp.New(store, notifier).Register(mux)
	legacyissuer.New(store).Register(mux)

	srv := &http.Server{
		Addr:              addr,
		Handler:           httpx.Correlation(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() {
		log.Info("simulador escuchando", "addr", addr, "webhookUrl", webhookURL)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("servidor: %w", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
