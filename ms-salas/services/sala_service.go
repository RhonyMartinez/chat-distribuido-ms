package services

import (
	"context"
	"strings"

	"unichat/ms-salas/entities"
	"unichat/ms-salas/repositories"
)

type RoomService struct {
	repository repositories.RoomRepository
}

func NewRoomService(repository repositories.RoomRepository) *RoomService {
	return &RoomService{repository: repository}
}

func (s *RoomService) Create(ctx context.Context, name string) (entities.Room, bool, error) {
	return s.CreateWithNotifications(ctx, name, false)
}

func (s *RoomService) CreateWithNotifications(ctx context.Context, name string, notificationsActive bool) (entities.Room, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return entities.Room{}, false, nil
	}
	room := entities.Room{
		ID:                  name,
		Name:                name,
		Members:             []string{},
		NotificationsActive: notificationsActive,
	}
	created, err := s.repository.Create(ctx, room)
	return room, created, err
}

func (s *RoomService) List(ctx context.Context) ([]entities.Room, error) {
	return s.repository.List(ctx)
}

func (s *RoomService) Get(ctx context.Context, roomID string) (entities.Room, bool, error) {
	return s.repository.Get(ctx, roomID)
}

func (s *RoomService) SetNotificationsActive(ctx context.Context, roomID string, active bool) (entities.Room, bool, error) {
	return s.repository.SetNotificationsActive(ctx, roomID, active)
}

func (s *RoomService) Join(ctx context.Context, roomID, username string) (entities.Room, bool, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return entities.Room{}, false, nil
	}
	return s.repository.Join(ctx, roomID, username)
}
