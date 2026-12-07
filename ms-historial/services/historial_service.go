package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"unichat/ms-historial/entities"
	"unichat/ms-historial/repositories"
)

var ErrMissingEventID = errors.New("eventId is required")

type HistoryService struct {
	repository *repositories.MemoryMessageRepository
}

func NewHistoryService(repository *repositories.MemoryMessageRepository) *HistoryService {
	return &HistoryService{repository: repository}
}

func (s *HistoryService) ProcesarMensaje(body []byte) error {
	var message entities.Message
	if err := json.Unmarshal(body, &message); err != nil {
		return fmt.Errorf("decode event JSON: %w", err)
	}
	if strings.TrimSpace(message.EventID) == "" {
		return ErrMissingEventID
	}
	s.repository.Save(message)
	return nil
}

func (s *HistoryService) ListByRoom(room string) []entities.Message {
	return s.repository.ListByRoom(room)
}

func (s *HistoryService) Page(room string, page, limit int) ([]entities.Message, int) {
	all := s.repository.ListByRoom(room)
	total := len(all)
	if total == 0 || page > (total+limit-1)/limit {
		return make([]entities.Message, 0), total
	}
	end := total - (page-1)*limit
	start := end - limit
	if start < 0 {
		start = 0
	}
	pageMessages := make([]entities.Message, end-start)
	copy(pageMessages, all[start:end])
	return pageMessages, total
}
