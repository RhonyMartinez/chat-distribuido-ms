package repositories

import (
	"sync"

	"unichat/ms-salas/entities"
)

type MemoryRoomRepository struct {
	mu    sync.RWMutex
	rooms map[string]entities.Room
}

func NewMemoryRoomRepository() *MemoryRoomRepository {
	return &MemoryRoomRepository{rooms: make(map[string]entities.Room)}
}

func (r *MemoryRoomRepository) Create(room entities.Room) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.rooms[room.ID]; exists {
		return false
	}
	r.rooms[room.ID] = room
	return true
}

func (r *MemoryRoomRepository) List() []entities.Room {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rooms := make([]entities.Room, 0, len(r.rooms))
	for _, room := range r.rooms {
		rooms = append(rooms, room)
	}
	return rooms
}

func (r *MemoryRoomRepository) Join(roomID, username string) (entities.Room, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	room, exists := r.rooms[roomID]
	if !exists {
		return entities.Room{}, false
	}
	for _, member := range room.Members {
		if member == username {
			return room, true
		}
	}
	room.Members = append(room.Members, username)
	r.rooms[roomID] = room
	return room, true
}

func (r *MemoryRoomRepository) Get(roomID string) (entities.Room, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	room, exists := r.rooms[roomID]
	return room, exists
}

func (r *MemoryRoomRepository) SetNotificationsActive(roomID string, active bool) (entities.Room, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	room, exists := r.rooms[roomID]
	if !exists {
		return entities.Room{}, false
	}
	room.NotificationsActive = active
	r.rooms[roomID] = room
	return room, true
}
