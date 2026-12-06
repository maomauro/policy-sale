package resilience

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newTestBreaker() (*Breaker, *clock) {
	c := &clock{t: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	return NewBreaker(BreakerConfig{FailureThreshold: 5, OpenFor: 30 * time.Second, SuccessThreshold: 2, Now: c.now}), c
}

// call simula una llamada completa: pide permiso e informa el resultado.
func call(b *Breaker, ok bool) error {
	if _, err := b.Allow(); err != nil {
		return err
	}
	if ok {
		b.Success()
	} else {
		b.Failure()
	}
	return nil
}

func TestRC06_SeAbreTrasCincoFallosSeguidos(t *testing.T) {
	b, _ := newTestBreaker()
	for i := 1; i <= 4; i++ {
		if err := call(b, false); err != nil {
			t.Fatalf("el fallo %d no debía abrirlo: %v", i, err)
		}
	}
	if b.Open() {
		t.Fatal("con 4 fallos debe seguir cerrado")
	}
	if err := call(b, false); err != nil {
		t.Fatal(err)
	}
	if !b.Open() {
		t.Fatal("con 5 fallos seguidos debe abrirse")
	}
	if wait, err := b.Allow(); !errors.Is(err, ErrOpen) || wait != 30*time.Second {
		t.Fatalf("abierto debe rechazar y pedir esperar 30 s: wait=%v err=%v", wait, err)
	}
}

func TestRC06_UnExitoReiniciaLaCuentaDeFallos(t *testing.T) {
	b, _ := newTestBreaker()
	for i := 0; i < 4; i++ {
		_ = call(b, false)
	}
	_ = call(b, true)
	for i := 0; i < 4; i++ {
		_ = call(b, false)
	}
	if b.Open() {
		t.Fatal("los fallos deben ser seguidos: un éxito reinicia la cuenta")
	}
}

func TestRC06_AbiertoRechazaYLuegoProbaYSeCierraTrasDosExitos(t *testing.T) {
	b, c := newTestBreaker()
	for i := 0; i < 5; i++ {
		_ = call(b, false)
	}
	c.advance(29 * time.Second)
	if _, err := b.Allow(); !errors.Is(err, ErrOpen) {
		t.Fatal("antes de 30 s sigue rechazando")
	}
	c.advance(time.Second)

	if _, err := b.Allow(); err != nil {
		t.Fatalf("a los 30 s debe dejar pasar una prueba: %v", err)
	}
	b.Success()
	if err := call(b, true); err != nil {
		t.Fatalf("tras el primer éxito sigue semiabierto y deja probar: %v", err)
	}
	if b.Open() {
		t.Fatal("tras 2 éxitos seguidos debe cerrarse")
	}
	// Cerrado otra vez: necesita 5 fallos nuevos para abrirse.
	for i := 0; i < 4; i++ {
		_ = call(b, false)
	}
	if b.Open() {
		t.Fatal("la cuenta de fallos debe empezar de cero al cerrarse")
	}
}

func TestRC06_SemiabiertoDejaUnaSolaPruebaALaVez(t *testing.T) {
	b, c := newTestBreaker()
	for i := 0; i < 5; i++ {
		_ = call(b, false)
	}
	c.advance(30 * time.Second)

	if _, err := b.Allow(); err != nil {
		t.Fatal(err)
	}
	wait, err := b.Allow()
	if !errors.Is(err, ErrOpen) || wait <= 0 {
		t.Fatalf("mientras otra llamada prueba, las demás esperan: wait=%v err=%v", wait, err)
	}
	b.Success()
	if _, err := b.Allow(); err != nil {
		t.Fatalf("terminada la prueba se puede probar de nuevo: %v", err)
	}
}

func TestRC06_UnFalloEnSemiabiertoLoVuelveAAbrir(t *testing.T) {
	b, c := newTestBreaker()
	for i := 0; i < 5; i++ {
		_ = call(b, false)
	}
	c.advance(30 * time.Second)
	_ = call(b, true) // un éxito, falta otro
	_ = call(b, false)

	if !b.Open() {
		t.Fatal("un fallo en semiabierto debe abrirlo de nuevo")
	}
	if wait, err := b.Allow(); !errors.Is(err, ErrOpen) || wait != 30*time.Second {
		t.Fatalf("debe esperar otros 30 s completos: wait=%v err=%v", wait, err)
	}
}

func TestRC06_ReleaseLiberaLaPruebaSinContarComoFalloNiExito(t *testing.T) {
	b, c := newTestBreaker()
	for i := 0; i < 5; i++ {
		_ = call(b, false)
	}
	c.advance(30 * time.Second)
	if _, err := b.Allow(); err != nil {
		t.Fatal(err)
	}
	b.Release()
	if _, err := b.Allow(); err != nil {
		t.Fatalf("tras liberar la prueba otra llamada puede ocupar su lugar: %v", err)
	}
	b.Success()
	_ = call(b, true)
	if b.Open() {
		t.Fatal("la llamada liberada no debía contar: bastan 2 éxitos para cerrar")
	}
}

func TestNewBreaker_UsaLosValoresDeLaADRPorDefecto(t *testing.T) {
	b := NewBreaker(BreakerConfig{})
	if b.cfg.FailureThreshold != 5 || b.cfg.OpenFor != 30*time.Second || b.cfg.SuccessThreshold != 2 {
		t.Fatalf("valores por defecto inesperados: %+v", b.cfg)
	}
}

func TestBreaker_EsSeguroEntreGoroutines(t *testing.T) {
	b := NewBreaker(BreakerConfig{FailureThreshold: 3, OpenFor: time.Millisecond, SuccessThreshold: 1})
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if _, err := b.Allow(); err != nil {
					continue
				}
				if (i+j)%3 == 0 {
					b.Success()
				} else {
					b.Failure()
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestBreaker_RegistraCadaCambioDeEstado(t *testing.T) {
	var out bytes.Buffer
	c := &clock{t: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	b := NewBreaker(BreakerConfig{
		FailureThreshold: 2, OpenFor: 30 * time.Second, SuccessThreshold: 1, Now: c.now,
		Name: "psp", Log: slog.New(slog.NewTextHandler(&out, nil)),
	})

	_ = call(b, false)
	if out.Len() != 0 {
		t.Fatalf("un fallo suelto no se registra: %s", out.String())
	}
	_ = call(b, false)
	if got := out.String(); !strings.Contains(got, "level=WARN") || !strings.Contains(got, "abierto") || !strings.Contains(got, "breaker=psp") {
		t.Fatalf("al abrirse debe registrar un WARN con el nombre del tercero: %s", got)
	}

	out.Reset()
	c.advance(30 * time.Second)
	_ = call(b, true)
	got := out.String()
	if !strings.Contains(got, "semiabierto") || !strings.Contains(got, "cerrado") || strings.Count(got, "level=INFO") != 2 {
		t.Fatalf("debe registrar el paso a semiabierto y el cierre, ambos INFO: %s", got)
	}
}
