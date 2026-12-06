package outbox

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

type requeue struct {
	ID string
	At time.Time
}

// fakeStore entrega una vez los mensajes preparados y anota lo que el relay le pide.
type fakeStore struct {
	mu       sync.Mutex
	msgs     []Message
	retried  []requeue
	deferred []requeue
	limit    int
	lease    time.Duration
}

func (s *fakeStore) Claim(_ context.Context, _ time.Time, lease time.Duration, limit int) ([]Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limit, s.lease = limit, lease
	out := s.msgs
	s.msgs = nil
	return out, nil
}

func (s *fakeStore) Retry(_ context.Context, id string, _ int, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.retried = append(s.retried, requeue{id, at})
	return nil
}

func (s *fakeStore) Defer(_ context.Context, id string, _ int, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deferred = append(s.deferred, requeue{id, at})
	return nil
}

func noJitter() Schedule {
	s := DefaultSchedule()
	s.Rand = func() float64 { return 0.5 } // 0,5 deja el jitter en cero
	return s
}

func newRelay(store Store, handlers map[string]Handler) *Relay {
	return New(Config{
		Store: store, Handlers: handlers, Schedule: noJitter(),
		Now: func() time.Time { return t0 },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func TestSchedule_UsaLasEsperasDeLaADR0005(t *testing.T) {
	s := noJitter()
	want := []time.Duration{1, 2, 4, 8, 16}
	for i, w := range want {
		if got := s.Wait(i + 1); got != w*time.Second {
			t.Errorf("espera tras el intento %d: %v, se esperaba %v", i+1, got, w*time.Second)
		}
	}
	if s.MaxAttempts() != 6 {
		t.Fatalf("un intento inicial y 5 reintentos son 6 llamadas, hay %d", s.MaxAttempts())
	}
	if got := s.Wait(9); got != 16*time.Second {
		t.Fatalf("pasado el último intento se repite la última espera: %v", got)
	}
}

func TestSchedule_ElJitterVaMasMenos20PorCiento(t *testing.T) {
	low, high := DefaultSchedule(), DefaultSchedule()
	low.Rand = func() float64 { return 0 }
	high.Rand = func() float64 { return 0.999999 }
	if got := low.Wait(3); got != 3200*time.Millisecond {
		t.Errorf("mínimo: %v", got)
	}
	if got := high.Wait(3); got < 4790*time.Millisecond || got > 4800*time.Millisecond {
		t.Errorf("máximo: %v", got)
	}
}

func TestRelay_ReclamaConLaTandaYElPlazoConfigurados(t *testing.T) {
	store := &fakeStore{}
	r := New(Config{Store: store, Lease: 40 * time.Second, Batch: 7})
	if _, err := r.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.limit != 7 || store.lease != 40*time.Second {
		t.Fatalf("limit=%d lease=%v", store.limit, store.lease)
	}
}

func TestRelay_UnMensajeResueltoNoSeVuelveAProgramar(t *testing.T) {
	store := &fakeStore{msgs: []Message{{ID: "m1", Type: "T", Attempts: 1}}}
	r := newRelay(store, map[string]Handler{"T": func(context.Context, Message) Result { return Result{Kind: Settled} }})
	if n, _ := r.Tick(context.Background()); n != 1 {
		t.Fatalf("reclamó %d", n)
	}
	if len(store.retried)+len(store.deferred) != 0 {
		t.Fatal("el manejador ya lo dejó resuelto")
	}
}

func TestRelay_UnReintentoEsperaSegunElIntento(t *testing.T) {
	store := &fakeStore{msgs: []Message{{ID: "m1", Type: "T", Attempts: 3}}}
	r := newRelay(store, map[string]Handler{"T": func(context.Context, Message) Result { return Result{Kind: Retry} }})
	_, _ = r.Tick(context.Background())

	if len(store.retried) != 1 || store.retried[0].ID != "m1" || !store.retried[0].At.Equal(t0.Add(4*time.Second)) {
		t.Fatalf("tras el intento 3 espera 4 s: %+v", store.retried)
	}
}

func TestRelay_UnDeferEsperaLoPedidoSinGastarElIntento(t *testing.T) {
	store := &fakeStore{msgs: []Message{{ID: "m1", Type: "T", Attempts: 2}}}
	r := newRelay(store, map[string]Handler{"T": func(context.Context, Message) Result {
		return Result{Kind: Defer, After: 12 * time.Second}
	}})
	_, _ = r.Tick(context.Background())

	if len(store.deferred) != 1 || !store.deferred[0].At.Equal(t0.Add(12*time.Second)) || len(store.retried) != 0 {
		t.Fatalf("deferred=%+v retried=%+v", store.deferred, store.retried)
	}
}

func TestRelay_UnTipoSinManejadorEsperaUnMinuto(t *testing.T) {
	store := &fakeStore{msgs: []Message{{ID: "m1", Type: "OTRO", Attempts: 1}}}
	r := newRelay(store, map[string]Handler{})
	_, _ = r.Tick(context.Background())

	if len(store.deferred) != 1 || !store.deferred[0].At.Equal(t0.Add(time.Minute)) {
		t.Fatalf("deferred=%+v", store.deferred)
	}
}

func TestRelay_UnPanicNoTumbaAlRelayNiALosDemasMensajes(t *testing.T) {
	store := &fakeStore{msgs: []Message{{ID: "malo", Type: "PANICO", Attempts: 1}, {ID: "bueno", Type: "OK", Attempts: 1}}}
	var served sync.WaitGroup
	served.Add(1)
	r := newRelay(store, map[string]Handler{
		"PANICO": func(context.Context, Message) Result { panic("fallo del manejador") },
		"OK":     func(context.Context, Message) Result { served.Done(); return Result{Kind: Settled} },
	})
	if _, err := r.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	served.Wait()
	if len(store.deferred) != 1 || store.deferred[0].ID != "malo" || !store.deferred[0].At.Equal(t0.Add(30*time.Second)) {
		t.Fatalf("el mensaje defectuoso debe esperar 30 s sin gastar el intento: %+v", store.deferred)
	}
}

func TestRelay_ProcesaLaTandaAlaPar(t *testing.T) {
	// Si se procesaran de a uno, el primero esperaría para siempre a los demás.
	store := &fakeStore{msgs: []Message{{ID: "a", Type: "T"}, {ID: "b", Type: "T"}, {ID: "c", Type: "T"}}}
	var started sync.WaitGroup
	started.Add(3)
	r := newRelay(store, map[string]Handler{"T": func(context.Context, Message) Result {
		started.Done()
		started.Wait()
		return Result{Kind: Settled}
	}})

	done := make(chan struct{})
	go func() { _, _ = r.Tick(context.Background()); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("los mensajes de la tanda no se procesan a la par")
	}
}

func TestRelay_AnotaElResultadoAunqueElContextoYaTermino(t *testing.T) {
	store := &fakeStore{msgs: []Message{{ID: "m1", Type: "T", Attempts: 1}}}
	ctx, cancel := context.WithCancel(context.Background())
	r := newRelay(store, map[string]Handler{"T": func(context.Context, Message) Result {
		cancel() // el relay se apaga mientras el mensaje está en curso
		return Result{Kind: Retry}
	}})
	_, _ = r.Tick(ctx)

	if len(store.retried) != 1 {
		t.Fatal("el resultado debe anotarse aunque el relay se esté apagando")
	}
}

func TestRelay_RunTerminaAlCancelarElContexto(t *testing.T) {
	store := &fakeStore{}
	r := New(Config{Store: store, Poll: time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run no terminó")
	}
}
