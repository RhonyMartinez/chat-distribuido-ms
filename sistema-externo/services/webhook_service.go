package services

import (
	"context"
	"sync"
	"time"

	"unichat/sistema-externo/dto"
	"unichat/sistema-externo/entities"
	"unichat/sistema-externo/repositories"
)

type WebhookService struct {
	repository *repositories.MemoryEventRepository
	notifier   EventNotifier
	receiveMu  sync.Mutex
}

func NewWebhookService(repository *repositories.MemoryEventRepository, notifier EventNotifier) *WebhookService {
	return &WebhookService{repository: repository, notifier: notifier}
}

func (s *WebhookService) Receive(ctx context.Context, input dto.WebhookEvent) (bool, error) {
	s.receiveMu.Lock()
	defer s.receiveMu.Unlock()

	if s.repository.Exists(input.EventID) {
		return false, nil
	}

	event := entities.Event{
		EventID:    input.EventID,
		Sala:       input.Sala,
		Usuario:    input.Usuario,
		Mensaje:    input.Mensaje,
		Fecha:      input.Fecha,
		RecibidoEn: time.Now().UTC().Format(time.RFC3339),
	}
	if s.notifier != nil {
		if err := s.notifier.Send(ctx, event); err != nil {
			return false, err
		}
	}

	return s.repository.Save(event), nil
}

func (s *WebhookService) List() []entities.Event {
	return s.repository.List()
}
