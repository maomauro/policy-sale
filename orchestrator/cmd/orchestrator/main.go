// Command orchestrator arranca el orquestador de órdenes de policy-sale.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maomauro/policy-sale/orchestrator/internal/issuing/adapters/out/issuingclient"
	issuingapp "github.com/maomauro/policy-sale/orchestrator/internal/issuing/application"
	operationsapi "github.com/maomauro/policy-sale/orchestrator/internal/operations/adapters/httpapi"
	operationspg "github.com/maomauro/policy-sale/orchestrator/internal/operations/adapters/postgres"
	operationsapp "github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
	operationsdomain "github.com/maomauro/policy-sale/orchestrator/internal/operations/domain"
	"github.com/maomauro/policy-sale/orchestrator/internal/orders/adapters/httpapi"
	orderspg "github.com/maomauro/policy-sale/orchestrator/internal/orders/adapters/postgres"
	ordersapp "github.com/maomauro/policy-sale/orchestrator/internal/orders/application"
	paymentsapi "github.com/maomauro/policy-sale/orchestrator/internal/payments/adapters/httpapi"
	"github.com/maomauro/policy-sale/orchestrator/internal/payments/adapters/out/pspclient"
	paymentsapp "github.com/maomauro/policy-sale/orchestrator/internal/payments/application"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/config"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/crypto"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/database"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/httpx"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/observability"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/outbox/outboxpg"
	"github.com/maomauro/policy-sale/orchestrator/internal/platform/resilience"
	"github.com/maomauro/policy-sale/orchestrator/internal/quoting/adapters/out/quoterclient"
	quotingapp "github.com/maomauro/policy-sale/orchestrator/internal/quoting/application"
	reconciliationpg "github.com/maomauro/policy-sale/orchestrator/internal/reconciliation/adapters/out/postgres"
	reconciliationapp "github.com/maomauro/policy-sale/orchestrator/internal/reconciliation/application"
	"github.com/maomauro/policy-sale/orchestrator/migrations"
)

// Valores iniciales del flujo en vivo de la consola, sin medir (ADR-0010): hasta 200 consolas por
// réplica, un buzón de 64 avisos por consola y una línea de vida cada 15 s para que los proxies
// no corten una conexión sin tráfico.
const (
	streamMaxConnections = 200
	streamBuffer         = 64
	streamHeartbeat      = 15 * time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(os.Getenv("HTTP_ADDR")))
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("el orquestador terminó con error", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL, 30*time.Second)
	if err != nil {
		return err
	}
	defer pool.Close()

	if _, err := database.Migrate(ctx, pool, migrations.FS, log); err != nil {
		return err
	}

	protector, err := crypto.NewProtector(cfg.FieldEncryptionKey, cfg.SearchHashKey)
	if err != nil {
		return err
	}
	// Sin Timeout propio: cada cliente fija el plazo de su llamada (2 s cotizador, 5 s pasarela,
	// 10 s emisor) y la solicitud tiene además su tope total.
	client := &http.Client{}
	// Reintentos del cotizador dentro de la solicitud: 3 intentos, esperas de
	// 200 y 400 ms con ±20 % (valores iniciales, sin medir; ver ADR-0005).
	retry := resilience.Policy{Attempts: 3, Base: 200 * time.Millisecond, Jitter: 0.2}
	repo := orderspg.NewRepository(pool, protector)
	// Cada tercero tiene su propio circuit breaker, con los valores del ADR-0005 (se abre
	// tras 5 fallos seguidos, prueba a los 30 s, se cierra tras 2 éxitos). Con el breaker
	// abierto, POST /orders no llama al tercero y la orden pasa de inmediato a FAILED.
	quoter := quotingapp.Guard(quoterclient.New(cfg.QuoterURL, client, quoterclient.DefaultTimeout), resilience.NewBreaker(resilience.BreakerConfig{Name: "quoter", Log: log}))
	// Crear pagos y consultarlos hablan con la misma pasarela: comparten el breaker.
	pspBreaker := resilience.NewBreaker(resilience.BreakerConfig{Name: "psp", Log: log})
	pspHTTP := pspclient.New(cfg.PSPURL, client, pspclient.DefaultTimeout)
	psp := paymentsapp.Guard(pspHTTP, pspBreaker)
	pspLookup := paymentsapp.GuardLookup(pspHTTP, pspBreaker)
	orders := ordersapp.NewService(repo, quoter, psp, retry, cfg.RequestTimeout, log)

	// Relay del outbox (ADR-0001): entrega el mensaje ISSUE_POLICY al servicio de emisión
	// con reintentos de 1, 2, 4, 8 y 16 s, DLQ y un circuit breaker propio del emisor
	// (5 fallos seguidos, prueba a los 30 s, se cierra tras 2 éxitos; ADR-0005).
	schedule := outbox.DefaultSchedule()
	issuer := issuingapp.Guard(issuingclient.New(cfg.IssuingURL, cfg.IssuingAPIKey, client, issuingclient.DefaultTimeout),
		resilience.NewBreaker(resilience.BreakerConfig{Name: "issuer", Log: log}))
	issuing := issuingapp.NewService(repo, issuer, schedule.MaxAttempts(), log)
	relay := outbox.New(outbox.Config{
		Store:    outboxpg.New(pool),
		Handlers: map[string]outbox.Handler{ordersapp.IssuePolicyType: issuing.Handle},
		Schedule: schedule,
		Log:      log,
	})
	relayCtx, stopRelay := context.WithCancel(ctx)
	relayDone := make(chan struct{})
	go func() {
		defer close(relayDone)
		relay.Run(relayCtx)
	}()
	defer func() {
		stopRelay()
		<-relayDone // espera a los mensajes que ya estaban en curso
	}()

	// Reconciliación de órdenes atascadas (ADR-0005, ADR-0011): cada ReconciliationInterval busca las
	// órdenes sin cambio de estado desde hace más de ReconciliationStuckAfter y comprueba con el
	// tercero qué pasó. Varias instancias pueden correrla a la vez: el reclamo usa SKIP LOCKED.
	reconciler := reconciliationapp.NewService(reconciliationpg.New(pool), repo, pspLookup, orders, reconciliationapp.Config{
		Interval: cfg.ReconciliationInterval, StuckAfter: cfg.ReconciliationStuckAfter,
	}, log)
	reconcileCtx, stopReconcile := context.WithCancel(ctx)
	reconcileDone := make(chan struct{})
	go func() {
		defer close(reconcileDone)
		reconciler.Run(reconcileCtx)
	}()
	defer func() {
		stopReconcile()
		<-reconcileDone
	}()

	// Sesión del operador de la consola (ADR-0008). Sin operador sembrado no hay con quién iniciar
	// sesión; en local lo siembran SEED_OPERATOR_USERNAME y SEED_OPERATOR_PASSWORD.
	signer, err := operationsdomain.NewTokenSigner(cfg.ConsoleSessionSecret)
	if err != nil {
		return err
	}
	auth := operationsapp.NewAuthService(operationspg.NewStore(pool), signer, cfg.ConsoleSessionTTL, log)
	if cfg.SeedOperatorUsername != "" {
		if err := auth.Seed(ctx, cfg.SeedOperatorUsername, cfg.SeedOperatorPassword); err != nil {
			return err
		}
	}

	mux := http.NewServeMux()
	mux.Handle("GET /health", observability.HealthHandler(pool))
	httpapi.New(orders, protector, cfg.ChannelAPIKey, log).Register(mux)
	paymentsapi.New(orders, cfg.WebhookSecretCurrent, cfg.WebhookSecretPrevious, log).Register(mux)
	sessionAPI := operationsapi.New(auth, log)
	sessionAPI.Register(mux)
	console := operationsapp.NewConsole(operationspg.NewReader(pool), repo)
	operationsapi.NewConsole(console, protector, sessionAPI.Require, log).Register(mux)

	// Flujo en vivo de la consola (ADR-0010): un escuchador por réplica toma los avisos que la base
	// emite en cada cambio de orden (migración 0003) y el hub los reparte a las consolas conectadas.
	hub := operationsapp.NewHub(streamMaxConnections, streamBuffer)
	operationsapi.NewEvents(hub, sessionAPI.Require, streamHeartbeat, log).Register(mux)
	listenCtx, stopListen := context.WithCancel(ctx)
	listenDone := make(chan struct{})
	go func() {
		defer close(listenDone)
		operationspg.NewListener(pool, hub, log).Run(listenCtx)
	}()
	defer func() {
		stopListen()
		<-listenDone
	}()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpx.Correlation(mux),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      cfg.RequestTimeout + 10*time.Second,
	}
	// Las conexiones del flujo en vivo no terminan solas: al apagar se cierran para no esperar el tope.
	srv.RegisterOnShutdown(hub.DisconnectAll)

	errc := make(chan error, 1)
	go func() {
		log.Info("orquestador escuchando", "addr", cfg.HTTPAddr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}
