package resilience

import (
	"context"
	"errors"
	"testing"
	"time"
)

var errBoom = errors.New("boom")

// fixed devuelve una política sin esperas reales y con Rand en 0,5 (sin variación).
func fixed(attempts int, slept *[]time.Duration) Policy {
	return Policy{
		Attempts: attempts, Base: 200 * time.Millisecond, Jitter: 0.2,
		Rand: func() float64 { return 0.5 },
		Sleep: func(_ context.Context, d time.Duration) error {
			*slept = append(*slept, d)
			return nil
		},
	}
}

func always(error) bool { return true }

func TestDo_ExitoALaPrimera(t *testing.T) {
	var slept []time.Duration
	n, err := fixed(3, &slept).Do(context.Background(), always, func(context.Context) error { return nil })
	if err != nil || n != 1 || len(slept) != 0 {
		t.Fatalf("n=%d err=%v esperas=%v", n, err, slept)
	}
}

func TestDo_ReintentaConEsperaExponencial(t *testing.T) {
	var slept []time.Duration
	calls := 0
	n, err := fixed(3, &slept).Do(context.Background(), always, func(context.Context) error {
		calls++
		return errBoom
	})
	if !errors.Is(err, errBoom) || n != 3 || calls != 3 {
		t.Fatalf("n=%d calls=%d err=%v", n, calls, err)
	}
	want := []time.Duration{200 * time.Millisecond, 400 * time.Millisecond}
	if len(slept) != 2 || slept[0] != want[0] || slept[1] != want[1] {
		t.Fatalf("esperas = %v, se esperaba %v", slept, want)
	}
}

func TestDo_SeRecuperaAlSegundoIntento(t *testing.T) {
	var slept []time.Duration
	calls := 0
	n, err := fixed(3, &slept).Do(context.Background(), always, func(context.Context) error {
		calls++
		if calls == 1 {
			return errBoom
		}
		return nil
	})
	if err != nil || n != 2 || len(slept) != 1 {
		t.Fatalf("n=%d err=%v esperas=%v", n, err, slept)
	}
}

func TestDo_NoReintentaLoQueNoEsReintentable(t *testing.T) {
	var slept []time.Duration
	calls := 0
	n, err := fixed(3, &slept).Do(context.Background(), func(error) bool { return false }, func(context.Context) error {
		calls++
		return errBoom
	})
	if !errors.Is(err, errBoom) || n != 1 || calls != 1 || len(slept) != 0 {
		t.Fatalf("n=%d calls=%d err=%v", n, calls, err)
	}
}

func TestDo_LaVariacionQuedaDentroDelRango(t *testing.T) {
	var slept []time.Duration
	p := fixed(2, &slept)
	for _, r := range []float64{0, 0.999999} {
		r := r
		p.Rand = func() float64 { return r }
		d := p.backoff(1)
		if d < 160*time.Millisecond || d > 240*time.Millisecond {
			t.Errorf("rand=%v: espera %v fuera de ±20 %% de 200 ms", r, d)
		}
	}
}

func TestDo_SeDetieneCuandoElContextoTermina(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var slept []time.Duration
	calls := 0
	n, err := fixed(5, &slept).Do(ctx, always, func(context.Context) error {
		calls++
		cancel()
		return errBoom
	})
	if n != 1 || calls != 1 || !errors.Is(err, errBoom) {
		t.Fatalf("n=%d calls=%d err=%v", n, calls, err)
	}
}

func TestDo_LaEsperaRealSeCancelaConElContexto(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	p := Policy{Attempts: 3, Base: time.Hour}
	start := time.Now()
	_, err := p.Do(ctx, always, func(context.Context) error { return errBoom })
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("err=%v tras %v", err, time.Since(start))
	}
}
