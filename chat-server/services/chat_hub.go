package services

import (
	"sync"

	"github.com/gorilla/websocket"
)

// Cliente representa una conexión WebSocket dentro de una sala.
type Cliente struct {
	Conn    *websocket.Conn
	Sala    string
	Usuario string
}

// ChatHub mantiene las conexiones locales de esta instancia.
type ChatHub struct {
	mu       sync.RWMutex
	clientes map[string]map[*Cliente]struct{}
}

func NewChatHub() *ChatHub {
	return &ChatHub{clientes: make(map[string]map[*Cliente]struct{})}
}

func (h *ChatHub) Registrar(cliente *Cliente) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clientes[cliente.Sala] == nil {
		h.clientes[cliente.Sala] = make(map[*Cliente]struct{})
	}
	h.clientes[cliente.Sala][cliente] = struct{}{}
}

func (h *ChatHub) Eliminar(cliente *Cliente) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clientes[cliente.Sala], cliente)
	if len(h.clientes[cliente.Sala]) == 0 {
		delete(h.clientes, cliente.Sala)
	}
}

func (h *ChatHub) Contar(sala string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clientes[sala])
}

func (h *ChatHub) Broadcast(sala string, payload []byte) {
	h.mu.RLock()
	clientes := make([]*Cliente, 0, len(h.clientes[sala]))
	for cliente := range h.clientes[sala] {
		clientes = append(clientes, cliente)
	}
	h.mu.RUnlock()

	for _, cliente := range clientes {
		_ = cliente.Conn.WriteMessage(websocket.TextMessage, payload)
	}
}

// BroadcastPayload permite usar el mismo callback para Pub/Sub de Redis.
func (h *ChatHub) BroadcastPayload(sala string) func([]byte) {
	return func(payload []byte) {
		h.Broadcast(sala, payload)
	}
}
