package repositories

import (
	"sync"

	"unichat/ms-historial/entities"
)

type MemoryMessageRepository struct {
	mu    sync.RWMutex
	seen  map[string]struct{}
	rooms map[string][]entities.Message
}

func NewMemoryMessageRepository() *MemoryMessageRepository {
	return &MemoryMessageRepository{
		seen:  make(map[string]struct{}),
		rooms: make(map[string][]entities.Message),
	}
}

func (r *MemoryMessageRepository) Save(message entities.Message) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.seen[message.EventID]; exists {
		return false
	}
	r.seen[message.EventID] = struct{}{}
	r.rooms[message.Sala] = append(r.rooms[message.Sala], message)
	return true
}

func (r *MemoryMessageRepository) ListByRoom(room string) []entities.Message {
	r.mu.RLock()
	defer r.mu.RUnlock()
	messages := make([]entities.Message, len(r.rooms[room]))
	copy(messages, r.rooms[room])
	return messages
}
