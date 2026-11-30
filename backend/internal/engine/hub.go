package engine

import (
	"sync"
)

// Event is a server-sent event.
type Event struct {
	ID   int64
	Type string
	Data any
}

// Hub fans events out to all SSE subscribers.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
	seq  int64
}

// NewHub creates an event hub.
func NewHub() *Hub { return &Hub{subs: map[chan Event]struct{}{}} }

// Subscribe returns a channel and an unsubscribe function.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 32)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}

// Publish broadcasts an event, dropping it for slow subscribers.
func (h *Hub) Publish(typ string, data any) {
	h.mu.Lock()
	h.seq++
	e := Event{ID: h.seq, Type: typ, Data: data}
	for ch := range h.subs {
		select {
		case ch <- e:
		default:
		}
	}
	h.mu.Unlock()
}
