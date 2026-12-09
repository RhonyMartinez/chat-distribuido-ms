package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"unichat/ms-historial/entities"
	"unichat/ms-historial/repositories"
)

var (
	ErrInvalidEvent   = errors.New("invalid chat event")
	ErrMissingEventID = fmt.Errorf("%w: eventId is required", ErrInvalidEvent)
)

type HistoryService struct {
	repository repositories.MessageRepository
}

func NewHistoryService(repository repositories.MessageRepository) *HistoryService {
	return &HistoryService{repository: repository}
}

func (s *HistoryService) ProcesarEvento(ctx context.Context, body []byte) error {
	var event entities.Message
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("%w: decode event JSON: %v", ErrInvalidEvent, err)
	}
	if strings.TrimSpace(event.EventID) == "" {
		return ErrMissingEventID
	}
	if event.Tipo == "" {
		event.Tipo = entities.EventTypeMessage
	}
	switch event.Tipo {
	case entities.EventTypeMessage, entities.EventTypeEntry, entities.EventTypeExit:
	default:
		return fmt.Errorf("%w: unsupported tipo %q", ErrInvalidEvent, event.Tipo)
	}
	if _, err := s.repository.Save(ctx, event); err != nil {
		return fmt.Errorf("save history event: %w", err)
	}
	return nil
}

func (s *HistoryService) Page(ctx context.Context, room string, page, limit int) ([]entities.Message, int, error) {
	return s.repository.PageByRoom(ctx, room, page, limit)
}
