package repositories

import (
	"context"

	"unichat/ms-historial/entities"
)

type MessageRepository interface {
	Save(context.Context, entities.Message) (bool, error)
	PageByRoom(context.Context, string, int, int) ([]entities.Message, int, error)
}
