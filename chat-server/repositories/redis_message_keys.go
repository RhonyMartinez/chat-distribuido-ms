package repositories

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

type MessageKeyStore struct {
	client *redis.Client
}

func NewMessageKeyStore(client *redis.Client) *MessageKeyStore {
	return &MessageKeyStore{client: client}
}

func (s *MessageKeyStore) Get(ctx context.Context, key string) (string, bool, error) {
	value, err := s.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (s *MessageKeyStore) SetIfAbsent(ctx context.Context, key, value string, ttl time.Duration) (bool, error) {
	return s.client.SetNX(ctx, key, value, ttl).Result()
}

func (s *MessageKeyStore) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return s.client.Set(ctx, key, value, ttl).Err()
}

func (s *MessageKeyStore) Delete(ctx context.Context, key string) error {
	return s.client.Del(ctx, key).Err()
}
