package repositories

import (
	"context"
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

func (r *MemoryMessageRepository) Save(_ context.Context, message entities.Message) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if message.Tipo == "" {
		message.Tipo = entities.EventTypeMessage
	}
	if _, exists := r.seen[message.EventID]; exists {
		return false, nil
	}
	r.seen[message.EventID] = struct{}{}
	r.rooms[message.Sala] = append(r.rooms[message.Sala], message)
	return true, nil
}

func (r *MemoryMessageRepository) PageByRoom(_ context.Context, room string, page, limit int) ([]entities.Message, int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	all := r.rooms[room]
	total := len(all)
	if total == 0 || page < 1 || limit < 1 || page > (total+limit-1)/limit {
		return make([]entities.Message, 0), total, nil
	}
	end := total - (page-1)*limit
	start := end - limit
	if start < 0 {
		start = 0
	}
	messages := make([]entities.Message, end-start)
	copy(messages, all[start:end])
	return messages, total, nil
}
