package services

import (
	"strings"

	"unichat/ms-salas/entities"
	"unichat/ms-salas/repositories"
)

type RoomService struct {
	repository *repositories.MemoryRoomRepository
}

func NewRoomService(repository *repositories.MemoryRoomRepository) *RoomService {
	return &RoomService{repository: repository}
}

func (s *RoomService) Create(name string) (entities.Room, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return entities.Room{}, false
	}
	room := entities.Room{ID: name, Name: name, Members: []string{}}
	return room, s.repository.Create(room)
}

func (s *RoomService) List() []entities.Room {
	return s.repository.List()
}

func (s *RoomService) Join(roomID, username string) (entities.Room, bool) {
	username = strings.TrimSpace(username)
	if username == "" {
		return entities.Room{}, false
	}
	return s.repository.Join(roomID, username)
}
