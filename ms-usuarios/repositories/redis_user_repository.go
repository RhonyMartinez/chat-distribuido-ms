package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/redis/go-redis/v9"
	"unichat/ms-usuarios/entities"
)

type RedisUserRepository struct {
	client *redis.Client
}

func NewRedisUserRepository(client *redis.Client) *RedisUserRepository {
	return &RedisUserRepository{client: client}
}

func (r *RedisUserRepository) Create(ctx context.Context, user entities.User) (bool, error) {
	created, err := r.client.SetNX(ctx, userKey(user.Username), user.Username, 0).Result()
	if err != nil {
		return false, fmt.Errorf("save user in Redis: %w", err)
	}
	return created, nil
}

func (r *RedisUserRepository) Find(ctx context.Context, username string) (entities.User, bool, error) {
	value, err := r.client.Get(ctx, userKey(username)).Result()
	if err == redis.Nil {
		return entities.User{}, false, nil
	}
	if err != nil {
		return entities.User{}, false, fmt.Errorf("find user in Redis: %w", err)
	}
	return entities.User{Username: value}, true, nil
}

func userKey(username string) string {
	hash := sha256.Sum256([]byte(username))
	return "users:username:" + hex.EncodeToString(hash[:])
}
