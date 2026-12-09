package repositories

import (
	"context"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5/pgxpool"
	"unichat/ms-historial/entities"
)

type PostgresMessageRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresMessageRepository(pool *pgxpool.Pool) *PostgresMessageRepository {
	return &PostgresMessageRepository{pool: pool}
}

func MigrateHistory(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin history migration: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(2003)"); err != nil {
		return fmt.Errorf("lock history migration: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS history_messages (
			id BIGSERIAL PRIMARY KEY,
			event_id TEXT NOT NULL UNIQUE,
			room_id TEXT NOT NULL,
			username TEXT NOT NULL DEFAULT '',
			message TEXT NOT NULL DEFAULT '',
			sent_at TEXT NOT NULL DEFAULT '',
			event_type TEXT NOT NULL DEFAULT 'mensaje'
		)`); err != nil {
		return fmt.Errorf("create history_messages table: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		ALTER TABLE history_messages
		ADD COLUMN IF NOT EXISTS event_type TEXT NOT NULL DEFAULT 'mensaje'`); err != nil {
		return fmt.Errorf("add history event type: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		CREATE INDEX IF NOT EXISTS history_messages_room_id_id_idx
		ON history_messages (room_id, id DESC)`); err != nil {
		return fmt.Errorf("create history_messages index: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit history migration: %w", err)
	}
	return nil
}

func (r *PostgresMessageRepository) Save(ctx context.Context, message entities.Message) (bool, error) {
	eventType := message.Tipo
	if eventType == "" {
		eventType = entities.EventTypeMessage
	}
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO history_messages (event_id, room_id, username, message, sent_at, event_type)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (event_id) DO NOTHING`,
		message.EventID, message.Sala, message.Usuario, message.Mensaje, message.Fecha, eventType)
	if err != nil {
		return false, fmt.Errorf("insert history message: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PostgresMessageRepository) PageByRoom(ctx context.Context, room string, page, limit int) ([]entities.Message, int, error) {
	if page < 1 || limit < 1 {
		return nil, 0, fmt.Errorf("page and limit must be positive")
	}

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM history_messages WHERE room_id = $1", room).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count history messages: %w", err)
	}
	if total == 0 || page > total {
		return make([]entities.Message, 0), total, nil
	}

	pageOffset := int64(page - 1)
	pageLimit := int64(limit)
	if pageOffset > math.MaxInt64/pageLimit {
		return make([]entities.Message, 0), total, nil
	}
	offset := pageOffset * pageLimit
	if offset >= int64(total) {
		return make([]entities.Message, 0), total, nil
	}

	rows, err := r.pool.Query(ctx, `
		SELECT event_id, room_id, username, message, sent_at, event_type
		FROM history_messages
		WHERE room_id = $1
		ORDER BY id DESC
		LIMIT $2 OFFSET $3`, room, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query history messages: %w", err)
	}
	defer rows.Close()

	messages := make([]entities.Message, 0)
	for rows.Next() {
		var message entities.Message
		if err := rows.Scan(&message.EventID, &message.Sala, &message.Usuario, &message.Mensaje, &message.Fecha, &message.Tipo); err != nil {
			return nil, 0, fmt.Errorf("read history message: %w", err)
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate history messages: %w", err)
	}
	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}
	return messages, total, nil
}
