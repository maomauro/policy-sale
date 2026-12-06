package application

import (
	"errors"
	"sync"
	"time"
)

// ErrTooManyStreams se devuelve cuando ya hay el máximo de consolas conectadas al flujo en vivo.
var ErrTooManyStreams = errors.New("operaciones: demasiadas conexiones al flujo en vivo")

// OrderChange avisa de que una orden cambió de estado (ADR-0010). Es lo único que viaja
// por el flujo: sin placa, documento ni otro dato personal. Para ver el detalle, la consola
// consulta GET /orders/{id}.
type OrderChange struct {
	OrderID   string    `json:"orderId"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Hub reparte los avisos de cambio de orden a las consolas conectadas.
//
// Es en memoria y de una sola réplica: cada réplica del orquestador escucha la base por su
// cuenta y reparte a sus propias consolas, así que no necesita coordinarse con las demás.
// Nunca se bloquea por una consola lenta: si a una se le llena su buzón, se le cierra la
// conexión; el navegador se reconecta solo y la consola vuelve a leer la lista (el flujo
// avisa, no es la fuente de verdad).
type Hub struct {
	mu     sync.Mutex
	subs   map[*Subscription]struct{}
	max    int
	buffer int
}

// NewHub crea un hub con un máximo de conexiones y un buzón de buffer avisos por conexión.
func NewHub(maxSubscribers, buffer int) *Hub {
	if maxSubscribers < 1 {
		maxSubscribers = 1
	}
	if buffer < 1 {
		buffer = 1
	}
	return &Hub{subs: map[*Subscription]struct{}{}, max: maxSubscribers, buffer: buffer}
}

// Subscription es la conexión de una consola. C se cierra cuando el hub la desconecta.
type Subscription struct {
	C   <-chan OrderChange
	ch  chan OrderChange
	hub *Hub
}

// Subscribe registra una conexión nueva o devuelve ErrTooManyStreams si no hay cupo.
func (h *Hub) Subscribe() (*Subscription, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.subs) >= h.max {
		return nil, ErrTooManyStreams
	}
	ch := make(chan OrderChange, h.buffer)
	s := &Subscription{C: ch, ch: ch, hub: h}
	h.subs[s] = struct{}{}
	return s, nil
}

// Close libera la conexión. Se puede llamar más de una vez.
func (s *Subscription) Close() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	s.hub.drop(s)
}

// drop quita y cierra una conexión; el llamador tiene el cerrojo.
func (h *Hub) drop(s *Subscription) {
	if _, ok := h.subs[s]; !ok {
		return
	}
	delete(h.subs, s)
	close(s.ch)
}

// Publish entrega el aviso a todas las conexiones sin esperar a ninguna. A la que tenga el
// buzón lleno le cierra la conexión (ver Hub).
func (h *Hub) Publish(c OrderChange) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		select {
		case s.ch <- c:
		default:
			h.drop(s)
		}
	}
}

// DisconnectAll cierra todas las conexiones. Se usa cuando se pierde la escucha de la base
// (pudo haber avisos que no llegaron: las consolas se reconectan y releen) y al apagar.
func (h *Hub) DisconnectAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		h.drop(s)
	}
}

// Len devuelve cuántas consolas hay conectadas.
func (h *Hub) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}
