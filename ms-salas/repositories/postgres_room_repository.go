package repositories

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"unichat/ms-salas/entities"
)

type PostgresRoomRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRoomRepository(pool *pgxpool.Pool) *PostgresRoomRepository {
	return &PostgresRoomRepository{pool: pool}
}

func MigrateRooms(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin rooms migration: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(2002)"); err != nil {
		return fmt.Errorf("lock rooms migration: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS rooms (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			notifications_active BOOLEAN NOT NULL DEFAULT FALSE
		)`); err != nil {
		return fmt.Errorf("create rooms table: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS room_members (
			room_id TEXT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
			username TEXT NOT NULL,
			PRIMARY KEY (room_id, username)
		)`); err != nil {
		return fmt.Errorf("create room_members table: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit rooms migration: %w", err)
	}
	return nil
}

func (r *PostgresRoomRepository) Create(ctx context.Context, room entities.Room) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO rooms (id, name, notifications_active)
		VALUES ($1, $2, $3)
		ON CONFLICT (id) DO NOTHING`,
		room.ID, room.Name, room.NotificationsActive)
	if err != nil {
		return false, fmt.Errorf("insert room: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PostgresRoomRepository) List(ctx context.Context) ([]entities.Room, error) {
	rows, err := r.pool.Query(ctx, roomQuery+`
		GROUP BY r.id
		ORDER BY r.id`)
	if err != nil {
		return nil, fmt.Errorf("query rooms: %w", err)
	}
	defer rows.Close()

	rooms, err := scanRooms(rows)
	if err != nil {
		return nil, fmt.Errorf("read rooms: %w", err)
	}
	return rooms, nil
}

func (r *PostgresRoomRepository) Join(ctx context.Context, roomID, username string) (entities.Room, bool, error) {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO room_members (room_id, username)
		SELECT id, $2 FROM rooms WHERE id = $1
		ON CONFLICT (room_id, username) DO NOTHING`,
		roomID, username)
	if err != nil {
		return entities.Room{}, false, fmt.Errorf("insert room member: %w", err)
	}
	return r.Get(ctx, roomID)
}

func (r *PostgresRoomRepository) Get(ctx context.Context, roomID string) (entities.Room, bool, error) {
	rows, err := r.pool.Query(ctx, roomQuery+`
		WHERE r.id = $1
		GROUP BY r.id`, roomID)
	if err != nil {
		return entities.Room{}, false, fmt.Errorf("query room: %w", err)
	}
	defer rows.Close()

	rooms, err := scanRooms(rows)
	if err != nil {
		return entities.Room{}, false, fmt.Errorf("read room: %w", err)
	}
	if len(rooms) == 0 {
		return entities.Room{}, false, nil
	}
	return rooms[0], true, nil
}

func (r *PostgresRoomRepository) SetNotificationsActive(ctx context.Context, roomID string, active bool) (entities.Room, bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE rooms SET notifications_active = $2 WHERE id = $1`,
		roomID, active)
	if err != nil {
		return entities.Room{}, false, fmt.Errorf("update room notifications: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return entities.Room{}, false, nil
	}
	return r.Get(ctx, roomID)
}

const roomQuery = `
	SELECT r.id, r.name, r.notifications_active,
	       COALESCE(array_agg(m.username ORDER BY m.username)
	                FILTER (WHERE m.username IS NOT NULL), ARRAY[]::TEXT[])
	FROM rooms r
	LEFT JOIN room_members m ON m.room_id = r.id
`

func scanRooms(rows pgx.Rows) ([]entities.Room, error) {
	rooms := make([]entities.Room, 0)
	for rows.Next() {
		var room entities.Room
		if err := rows.Scan(&room.ID, &room.Name, &room.NotificationsActive, &room.Members); err != nil {
			return nil, err
		}
		if room.Members == nil {
			room.Members = []string{}
		}
		rooms = append(rooms, room)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return rooms, nil
}
