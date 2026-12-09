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

func (s *HistoryService) ProcesarMensaje(ctx context.Context, body []byte) error {
	var message entities.Message
	if err := json.Unmarshal(body, &message); err != nil {
		return fmt.Errorf("%w: decode event JSON: %v", ErrInvalidEvent, err)
	}
	if strings.TrimSpace(message.EventID) == "" {
		return ErrMissingEventID
	}
	if _, err := s.repository.Save(ctx, message); err != nil {
		return fmt.Errorf("save history event: %w", err)
	}
	return nil
}

func (s *HistoryService) Page(ctx context.Context, room string, page, limit int) ([]entities.Message, int, error) {
	return s.repository.PageByRoom(ctx, room, page, limit)
}
