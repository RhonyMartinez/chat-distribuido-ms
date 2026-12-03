package services

import (
	"strings"

	"unichat/ms-usuarios/entities"
	"unichat/ms-usuarios/repositories"
)

type UserService struct {
	repository *repositories.MemoryUserRepository
}

func NewUserService(repository *repositories.MemoryUserRepository) *UserService {
	return &UserService{repository: repository}
}

func (s *UserService) Register(username string) (entities.User, bool) {
	user := entities.User{Username: strings.TrimSpace(username)}
	if user.Username == "" || !s.repository.Create(user) {
		return entities.User{}, false
	}
	return user, true
}

func (s *UserService) Find(username string) (entities.User, bool) {
	return s.repository.Find(username)
}
