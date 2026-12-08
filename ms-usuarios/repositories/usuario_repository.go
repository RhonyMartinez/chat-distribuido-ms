package repositories

import (
	"context"
	"sync"

	"unichat/ms-usuarios/entities"
)

type MemoryUserRepository struct {
	mu    sync.RWMutex
	users map[string]entities.User
}

func NewMemoryUserRepository() *MemoryUserRepository {
	return &MemoryUserRepository{users: make(map[string]entities.User)}
}

func (r *MemoryUserRepository) Create(_ context.Context, user entities.User) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.users[user.Username]; exists {
		return false, nil
	}
	r.users[user.Username] = user
	return true, nil
}

func (r *MemoryUserRepository) Find(_ context.Context, username string) (entities.User, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	user, exists := r.users[username]
	return user, exists, nil
}
