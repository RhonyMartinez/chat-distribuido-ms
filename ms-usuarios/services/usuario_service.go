package services

import (
	"context"
	"strings"

	"unichat/ms-usuarios/entities"
)

type UserService struct {
	repository userRepository
}

type userRepository interface {
	Create(context.Context, entities.User) (bool, error)
	Find(context.Context, string) (entities.User, bool, error)
}

func NewUserService(repository userRepository) *UserService {
	return &UserService{repository: repository}
}

func (s *UserService) Register(ctx context.Context, username string) (entities.User, bool, error) {
	user := entities.User{Username: strings.TrimSpace(username)}
	if user.Username == "" {
		return entities.User{}, false, nil
	}
	created, err := s.repository.Create(ctx, user)
	if err != nil {
		return entities.User{}, false, err
	}
	if !created {
		return entities.User{}, false, nil
	}
	return user, true, nil
}

func (s *UserService) Find(ctx context.Context, username string) (entities.User, bool, error) {
	return s.repository.Find(ctx, username)
}
