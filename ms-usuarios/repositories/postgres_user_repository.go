package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"unichat/ms-usuarios/entities"
)

type PostgresUserRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresUserRepository(pool *pgxpool.Pool) *PostgresUserRepository {
	return &PostgresUserRepository{pool: pool}
}

func MigrateUsers(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin users migration: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(2001)"); err != nil {
		return fmt.Errorf("lock users migration: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS users (
			username TEXT PRIMARY KEY CHECK (length(trim(username)) > 0)
		)`); err != nil {
		return fmt.Errorf("create users table: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit users migration: %w", err)
	}
	return nil
}

func MigrateLegacyUsersFromRedis(ctx context.Context, pool *pgxpool.Pool, legacyRedis *redis.Client) (int, error) {
	imported := 0
	var cursor uint64
	for {
		keys, nextCursor, err := legacyRedis.Scan(ctx, cursor, "users:username:*", 1000).Result()
		if err != nil {
			return imported, fmt.Errorf("scan legacy Redis users: %w", err)
		}
		for _, key := range keys {
			username, err := legacyRedis.Get(ctx, key).Result()
			if err == redis.Nil {
				continue
			}
			if err != nil {
				return imported, fmt.Errorf("read legacy Redis user: %w", err)
			}
			if username == "" {
				return imported, fmt.Errorf("legacy Redis key %q has an empty username", key)
			}
			tag, err := pool.Exec(ctx, `
				INSERT INTO users (username) VALUES ($1)
				ON CONFLICT (username) DO NOTHING`, username)
			if err != nil {
				return imported, fmt.Errorf("import legacy user %q: %w", username, err)
			}
			imported += int(tag.RowsAffected())
		}
		if nextCursor == 0 {
			return imported, nil
		}
		cursor = nextCursor
	}
}

func (r *PostgresUserRepository) Create(ctx context.Context, user entities.User) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO users (username) VALUES ($1)
		ON CONFLICT (username) DO NOTHING`, user.Username)
	if err != nil {
		return false, fmt.Errorf("save user in PostgreSQL: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PostgresUserRepository) Find(ctx context.Context, username string) (entities.User, bool, error) {
	var user entities.User
	err := r.pool.QueryRow(ctx, "SELECT username FROM users WHERE username = $1", username).Scan(&user.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return entities.User{}, false, nil
	}
	if err != nil {
		return entities.User{}, false, fmt.Errorf("find user in PostgreSQL: %w", err)
	}
	return user, true, nil
}
