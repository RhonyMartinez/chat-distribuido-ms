package repositories

import (
	"sync"

	"unichat/sistema-externo/entities"
)

type MemoryEventRepository struct {
	mu     sync.RWMutex
	events map[string]entities.Event
}

func NewMemoryEventRepository() *MemoryEventRepository {
	return &MemoryEventRepository{events: make(map[string]entities.Event)}
}

func (r *MemoryEventRepository) Save(event entities.Event) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.events[event.EventID]; exists {
		return false
	}
	r.events[event.EventID] = event
	return true
}

func (r *MemoryEventRepository) List() []entities.Event {
	r.mu.RLock()
	defer r.mu.RUnlock()
	events := make([]entities.Event, 0, len(r.events))
	for _, event := range r.events {
		events = append(events, event)
	}
	return events
}
