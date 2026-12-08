package repositories

import (
	"context"
	"sync"

	"unichat/ms-salas/entities"
)

type RoomRepository interface {
	Create(context.Context, entities.Room) (bool, error)
	List(context.Context) ([]entities.Room, error)
	Join(context.Context, string, string) (entities.Room, bool, error)
	Get(context.Context, string) (entities.Room, bool, error)
	SetNotificationsActive(context.Context, string, bool) (entities.Room, bool, error)
}

type MemoryRoomRepository struct {
	mu    sync.RWMutex
	rooms map[string]entities.Room
}

func NewMemoryRoomRepository() *MemoryRoomRepository {
	return &MemoryRoomRepository{rooms: make(map[string]entities.Room)}
}

func (r *MemoryRoomRepository) Create(_ context.Context, room entities.Room) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.rooms[room.ID]; exists {
		return false, nil
	}
	r.rooms[room.ID] = room
	return true, nil
}

func (r *MemoryRoomRepository) List(_ context.Context) ([]entities.Room, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rooms := make([]entities.Room, 0, len(r.rooms))
	for _, room := range r.rooms {
		rooms = append(rooms, room)
	}
	return rooms, nil
}

func (r *MemoryRoomRepository) Join(_ context.Context, roomID, username string) (entities.Room, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	room, exists := r.rooms[roomID]
	if !exists {
		return entities.Room{}, false, nil
	}
	for _, member := range room.Members {
		if member == username {
			return room, true, nil
		}
	}
	room.Members = append(room.Members, username)
	r.rooms[roomID] = room
	return room, true, nil
}

func (r *MemoryRoomRepository) Get(_ context.Context, roomID string) (entities.Room, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	room, exists := r.rooms[roomID]
	return room, exists, nil
}

func (r *MemoryRoomRepository) SetNotificationsActive(_ context.Context, roomID string, active bool) (entities.Room, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	room, exists := r.rooms[roomID]
	if !exists {
		return entities.Room{}, false, nil
	}
	room.NotificationsActive = active
	r.rooms[roomID] = room
	return room, true, nil
}
