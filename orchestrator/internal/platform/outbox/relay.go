package outbox

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const (
	defaultLease = 30 * time.Second
	defaultBatch = 10
	defaultPoll  = time.Second

	// settleTimeout es el plazo para anotar el resultado aunque el relay se esté apagando.
	settleTimeout = 5 * time.Second
	// unknownTypeWait es lo que espera un mensaje de un tipo sin manejador.
	unknownTypeWait = time.Minute
	// panicWait es lo que espera un mensaje cuyo manejador falló con un pánico.
	panicWait = 30 * time.Second
)

// Config reúne lo que necesita el relay.
type Config struct {
	Store    Store
	Handlers map[string]Handler
	Schedule Schedule
	// Lease es cuánto tiempo es dueño del mensaje quien lo reclama; debe superar con
	// holgura la llamada más larga (10 s al emisor). Por defecto 30 s.
	Lease time.Duration
	// Batch son los mensajes que reclama cada vez, y se procesan a la par. Por defecto 10.
	Batch int
	// Poll es cada cuánto busca mensajes cuando no hay trabajo pendiente. Por defecto 1 s.
	Poll time.Duration
	Now  func() time.Time
	Log  *slog.Logger
}

// Relay reclama los mensajes vencidos y los entrega a su manejador.
type Relay struct {
	cfg Config
}

// New crea el relay.
func New(cfg Config) *Relay {
	if cfg.Lease <= 0 {
		cfg.Lease = defaultLease
	}
	if cfg.Batch <= 0 {
		cfg.Batch = defaultBatch
	}
	if cfg.Poll <= 0 {
		cfg.Poll = defaultPoll
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if len(cfg.Schedule.Delays) == 0 {
		cfg.Schedule = DefaultSchedule()
	}
	return &Relay{cfg: cfg}
}

// Run procesa mensajes hasta que ctx termina, y espera a los que ya estaban en curso.
func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(r.cfg.Poll)
	defer ticker.Stop()
	for {
		n, err := r.Tick(ctx)
		if err != nil && ctx.Err() == nil {
			r.cfg.Log.Error("el relay no pudo reclamar mensajes", "error", err)
		}
		if n >= r.cfg.Batch {
			continue // hay más trabajo: no esperar
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Tick reclama y procesa una tanda de mensajes y espera a que terminen. Devuelve
// cuántos reclamó.
func (r *Relay) Tick(ctx context.Context) (int, error) {
	if ctx.Err() != nil {
		return 0, nil
	}
	msgs, err := r.cfg.Store.Claim(ctx, r.cfg.Now(), r.cfg.Lease, r.cfg.Batch)
	if err != nil {
		return 0, fmt.Errorf("outbox: reclamar mensajes: %w", err)
	}
	var wg sync.WaitGroup
	for _, msg := range msgs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.process(ctx, msg)
		}()
	}
	wg.Wait()
	return len(msgs), nil
}

func (r *Relay) process(ctx context.Context, msg Message) {
	log := r.cfg.Log.With("outboxId", msg.ID, "orderId", msg.OrderID, "type", msg.Type, "attempt", msg.Attempts)

	handler, ok := r.cfg.Handlers[msg.Type]
	if !ok {
		log.Error("no hay manejador para este tipo de mensaje; se vuelve a intentar más tarde")
		r.settle(log, func(ctx context.Context) error {
			return r.cfg.Store.Defer(ctx, msg.ID, msg.Attempts, r.cfg.Now().Add(unknownTypeWait))
		})
		return
	}

	res := r.call(ctx, handler, msg, log)
	switch res.Kind {
	case Settled:
	case Retry:
		wait := r.cfg.Schedule.Wait(msg.Attempts)
		log.Info("el intento falló; se reintenta", "wait", wait.String())
		r.settle(log, func(ctx context.Context) error {
			return r.cfg.Store.Retry(ctx, msg.ID, msg.Attempts, r.cfg.Now().Add(wait))
		})
	case Defer:
		log.Info("el mensaje espera sin gastar el intento", "wait", res.After.String())
		r.settle(log, func(ctx context.Context) error {
			return r.cfg.Store.Defer(ctx, msg.ID, msg.Attempts, r.cfg.Now().Add(res.After))
		})
	}
}

// call ejecuta el manejador y convierte un pánico en una espera, para que un mensaje
// defectuoso no tumbe al relay.
func (r *Relay) call(ctx context.Context, handler Handler, msg Message, log *slog.Logger) (res Result) {
	defer func() {
		if p := recover(); p != nil {
			log.Error("el manejador falló con un pánico", "panic", fmt.Sprint(p))
			res = Result{Kind: Defer, After: panicWait}
		}
	}()
	return handler(ctx, msg)
}

// settle anota el resultado aunque ctx ya haya terminado (el relay se está apagando).
func (r *Relay) settle(log *slog.Logger, fn func(ctx context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), settleTimeout)
	defer cancel()
	if err := fn(ctx); err != nil {
		// El mensaje queda IN_FLIGHT y otro relay lo reclama al vencer locked_until.
		log.Error("no se pudo anotar el resultado del mensaje", "error", err)
	}
}
