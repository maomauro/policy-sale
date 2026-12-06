package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	operationsapp "github.com/maomauro/policy-sale/orchestrator/internal/operations/application"
)

// changesChannel es el canal de PostgreSQL por el que el disparador de la tabla orders avisa
// (migración 0003).
const changesChannel = "order_changes"

// Publisher recibe lo que escucha la base (lo implementa operationsapp.Hub).
type Publisher interface {
	Publish(operationsapp.OrderChange)
	DisconnectAll()
}

// Listener escucha los avisos de cambio de orden de la base (LISTEN/NOTIFY, ADR-0010) y los
// pasa al Publisher. Usa una sola conexión dedicada por réplica, fuera del pool de consultas.
type Listener struct {
	pool *pgxpool.Pool
	pub  Publisher
	log  *slog.Logger
}

// NewListener crea el escuchador.
func NewListener(pool *pgxpool.Pool, pub Publisher, log *slog.Logger) *Listener {
	return &Listener{pool: pool, pub: pub, log: log}
}

// Run escucha hasta que ctx se cancela. Si se pierde la conexión con la base, reintenta con
// esperas de 1 s que se duplican hasta 30 s.
//
// Mientras no se escucha pueden perderse avisos, así que cada vez que la escucha se cae o se
// restablece se desconecta a todas las consolas: el navegador se reconecta solo y la consola
// vuelve a leer la lista, que es la fuente de verdad.
func (l *Listener) Run(ctx context.Context) {
	const maxDelay = 30 * time.Second
	delay := time.Second
	for ctx.Err() == nil {
		listening, err := l.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		l.pub.DisconnectAll()
		l.log.Warn("se perdió la escucha de cambios de orden; se reintenta", "error", err, "espera", delay.String())
		if listening {
			delay = time.Second // llegó a escuchar: la falla es nueva, no una base caída hace rato
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if delay *= 2; delay > maxDelay {
			delay = maxDelay
		}
	}
}

// listen abre la conexión, se suscribe y reparte avisos hasta que algo falla. listening dice si
// llegó a quedar suscrito.
func (l *Listener) listen(ctx context.Context) (listening bool, err error) {
	pooled, err := l.pool.Acquire(ctx)
	if err != nil {
		return false, fmt.Errorf("tomar una conexión: %w", err)
	}
	// La conexión se saca del pool: una conexión con LISTEN no debe volver a prestarse.
	conn := pooled.Hijack()
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()

	if _, err := conn.Exec(ctx, "LISTEN "+changesChannel); err != nil {
		return false, fmt.Errorf("LISTEN: %w", err)
	}
	// Las consolas que se conectaron mientras no se escuchaba no vieron los cambios de ese rato.
	l.pub.DisconnectAll()
	l.log.Info("escuchando cambios de orden", "canal", changesChannel)

	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return true, fmt.Errorf("esperar avisos: %w", err)
		}
		var change operationsapp.OrderChange
		if err := json.Unmarshal([]byte(n.Payload), &change); err != nil || change.OrderID == "" || change.Status == "" {
			l.log.Warn("aviso de cambio de orden ilegible; se ignora", "error", err)
			continue
		}
		l.pub.Publish(change)
	}
}
