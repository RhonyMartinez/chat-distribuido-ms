package repositories

import (
	"sync"

	"unichat/sistema-externo/entities"
)

type MemoryEventRepository struct {
	mu     sync.RWMutex
	seen   map[string]struct{}
	events []entities.Event
}

func NewMemoryEventRepository() *MemoryEventRepository {
	return &MemoryEventRepository{seen: make(map[string]struct{})}
}

func (r *MemoryEventRepository) Save(event entities.Event) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.seen[event.EventID]; exists {
		return false
	}
	r.seen[event.EventID] = struct{}{}
	r.events = append(r.events, event)
	return true
}

func (r *MemoryEventRepository) List() []entities.Event {
	r.mu.RLock()
	defer r.mu.RUnlock()
	events := make([]entities.Event, len(r.events))
	copy(events, r.events)
	return events
}
