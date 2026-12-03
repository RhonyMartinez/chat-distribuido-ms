package repositories

import (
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

func (r *MemoryUserRepository) Create(user entities.User) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.users[user.Username]; exists {
		return false
	}
	r.users[user.Username] = user
	return true
}

func (r *MemoryUserRepository) Find(username string) (entities.User, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	user, exists := r.users[username]
	return user, exists
}
