package services

import (
	"unichat/sistema-externo/dto"
	"unichat/sistema-externo/entities"
	"unichat/sistema-externo/repositories"
)

type WebhookService struct {
	repository *repositories.MemoryEventRepository
}

func NewWebhookService(repository *repositories.MemoryEventRepository) *WebhookService {
	return &WebhookService{repository: repository}
}

func (s *WebhookService) Receive(input dto.WebhookEvent) bool {
	return s.repository.Save(entities.Event{
		EventID: input.EventID,
		RoomID:  input.RoomID,
		User:    input.User,
		Message: input.Message,
		Date:    input.Date,
	})
}

func (s *WebhookService) List() []entities.Event {
	return s.repository.List()
}
