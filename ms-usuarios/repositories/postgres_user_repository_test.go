package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"unichat/ms-usuarios/entities"
)

func TestPostgresUserRepositoryPersistsUsersAcrossConnections(t *testing.T) {
	databaseURL := os.Getenv("MS_USUARIOS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set MS_USUARIOS_TEST_DATABASE_URL to run the PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open PostgreSQL pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping PostgreSQL: %v", err)
	}
	if err := MigrateUsers(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("migrate users schema: %v", err)
	}

	username := fmt.Sprintf("repository-test-%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "DELETE FROM users WHERE username = $1", username); err != nil {
		pool.Close()
		t.Fatalf("clean test user: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM users WHERE username = $1", username); err != nil {
			t.Errorf("clean test user: %v", err)
		}
		pool.Close()
	})

	repository := NewPostgresUserRepository(pool)
	created, err := repository.Create(ctx, entities.User{Username: username})
	if err != nil || !created {
		t.Fatalf("create user = (%v, %v), want (true, nil)", created, err)
	}
	created, err = repository.Create(ctx, entities.User{Username: username})
	if err != nil || created {
		t.Fatalf("duplicate create = (%v, %v), want (false, nil)", created, err)
	}

	secondPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open second PostgreSQL pool: %v", err)
	}
	defer secondPool.Close()
	persisted, found, err := NewPostgresUserRepository(secondPool).Find(ctx, username)
	if err != nil || !found || persisted.Username != username {
		t.Fatalf("find persisted user = (%+v, %v, %v), want %q", persisted, found, err, username)
	}
}

func TestMigrateLegacyUsersFromRedisIsIdempotent(t *testing.T) {
	databaseURL := os.Getenv("MS_USUARIOS_TEST_DATABASE_URL")
	redisURL := os.Getenv("MS_USUARIOS_TEST_REDIS_URL")
	if databaseURL == "" || redisURL == "" {
		t.Skip("set MS_USUARIOS_TEST_DATABASE_URL and MS_USUARIOS_TEST_REDIS_URL to run the migration integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open PostgreSQL pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
	})
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping PostgreSQL: %v", err)
	}
	if err := MigrateUsers(ctx, pool); err != nil {
		t.Fatalf("migrate users schema: %v", err)
	}

	redisOptions, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("parse Redis URL: %v", err)
	}
	legacyRedis := redis.NewClient(redisOptions)
	t.Cleanup(func() {
		if err := legacyRedis.Close(); err != nil {
			t.Errorf("close legacy Redis: %v", err)
		}
	})
	if err := legacyRedis.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping legacy Redis: %v", err)
	}

	username := fmt.Sprintf("legacy-test-%d", time.Now().UnixNano())
	hash := sha256.Sum256([]byte(username))
	key := "users:username:" + hex.EncodeToString(hash[:])
	if err := legacyRedis.Set(ctx, key, username, time.Minute).Err(); err != nil {
		t.Fatalf("seed legacy Redis user: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if err := legacyRedis.Del(cleanupCtx, key).Err(); err != nil {
			t.Errorf("clean legacy Redis key: %v", err)
		}
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM users WHERE username = $1", username); err != nil {
			t.Errorf("clean migrated user: %v", err)
		}
	})

	imported, err := MigrateLegacyUsersFromRedis(ctx, pool, legacyRedis)
	if err != nil || imported != 1 {
		t.Fatalf("first legacy import = (%d, %v), want (1, nil)", imported, err)
	}
	imported, err = MigrateLegacyUsersFromRedis(ctx, pool, legacyRedis)
	if err != nil || imported != 0 {
		t.Fatalf("second legacy import = (%d, %v), want (0, nil)", imported, err)
	}
	user, found, err := NewPostgresUserRepository(pool).Find(ctx, username)
	if err != nil || !found || user.Username != username {
		t.Fatalf("find migrated user = (%+v, %v, %v), want %q", user, found, err, username)
	}
}
