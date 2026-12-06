package application

import (
	"sync"
	"testing"
	"time"
)

func change(status string) OrderChange {
	return OrderChange{OrderID: "11111111-1111-1111-1111-111111111111", Status: status, UpdatedAt: time.Unix(1_700_000_000, 0).UTC()}
}

func mustSubscribe(t *testing.T, h *Hub) *Subscription {
	t.Helper()
	s, err := h.Subscribe()
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	return s
}

func TestHub_ReparteElAvisoATodasLasConexiones(t *testing.T) {
	h := NewHub(10, 4)
	a, b := mustSubscribe(t, h), mustSubscribe(t, h)
	h.Publish(change("PAID"))
	for name, s := range map[string]*Subscription{"a": a, "b": b} {
		select {
		case got := <-s.C:
			if got.Status != "PAID" {
				t.Errorf("%s recibió %q", name, got.Status)
			}
		default:
			t.Errorf("%s no recibió el aviso", name)
		}
	}
}

func TestHub_RespetaElMaximoDeConexionesYLiberaCupoAlCerrar(t *testing.T) {
	h := NewHub(2, 4)
	a := mustSubscribe(t, h)
	mustSubscribe(t, h)
	if _, err := h.Subscribe(); err != ErrTooManyStreams {
		t.Fatalf("esperaba ErrTooManyStreams, obtuve %v", err)
	}
	a.Close()
	if _, err := h.Subscribe(); err != nil {
		t.Fatalf("tras cerrar una conexión debía haber cupo: %v", err)
	}
}

func TestHub_UnaConsolaLentaSeDesconectaSinFrenarALasDemas(t *testing.T) {
	h := NewHub(10, 2)
	lenta, rapida := mustSubscribe(t, h), mustSubscribe(t, h)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 5; i++ {
			h.Publish(change("PAID"))
			<-rapida.C // la rápida lee cada aviso
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish se bloqueó por la consola lenta")
	}
	// A la lenta se le llenó el buzón (2): se le cierra la conexión tras entregar lo que tenía.
	n := 0
	for range lenta.C {
		n++
	}
	if n != 2 {
		t.Errorf("la lenta debía conservar los 2 avisos de su buzón, tuvo %d", n)
	}
	if h.Len() != 1 {
		t.Errorf("debía quedar solo la rápida, hay %d", h.Len())
	}
}

func TestHub_DisconnectAllCierraTodasYCloseEsIdempotente(t *testing.T) {
	h := NewHub(10, 2)
	a, b := mustSubscribe(t, h), mustSubscribe(t, h)
	h.DisconnectAll()
	for _, s := range []*Subscription{a, b} {
		if _, ok := <-s.C; ok {
			t.Error("el canal debía quedar cerrado")
		}
		s.Close() // no debe entrar en pánico
	}
	if h.Len() != 0 {
		t.Errorf("quedaron %d conexiones", h.Len())
	}
}

func TestHub_PublicarYCerrarAlMismoTiempoNoCarreraNiPanico(t *testing.T) {
	h := NewHub(100, 8)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				h.Publish(change("PAID"))
			}
		}()
		go func() {
			defer wg.Done()
			s, err := h.Subscribe()
			if err != nil {
				return
			}
			for k := 0; k < 3; k++ {
				select {
				case <-s.C:
				default:
				}
			}
			s.Close()
		}()
	}
	wg.Wait()
	h.DisconnectAll()
}
