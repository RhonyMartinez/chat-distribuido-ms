package services

import (
	"time"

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
		EventID:    input.EventID,
		Sala:       input.Sala,
		Usuario:    input.Usuario,
		Mensaje:    input.Mensaje,
		Fecha:      input.Fecha,
		RecibidoEn: time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *WebhookService) List() []entities.Event {
	return s.repository.List()
}
