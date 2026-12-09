package repositories

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const userSessionTTL = 30 * time.Second

var claimUserSessionScript = redis.NewScript(`
local current = redis.call("GET", KEYS[1])
if current and current ~= ARGV[1] then
	return 0
end
redis.call("SET", KEYS[1], ARGV[1], "EX", ARGV[2])
return 1
`)

var releaseUserSessionScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)

type RedisUserSessionRepository struct {
	client *redis.Client
}

func NewRedisUserSessionRepository(client *redis.Client) *RedisUserSessionRepository {
	return &RedisUserSessionRepository{client: client}
}

func (r *RedisUserSessionRepository) Claim(ctx context.Context, username, sessionID string) (bool, error) {
	result, err := claimUserSessionScript.Run(
		ctx,
		r.client,
		[]string{userSessionKey(username)},
		sessionID,
		int64(userSessionTTL/time.Second),
	).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}

func (r *RedisUserSessionRepository) Release(ctx context.Context, username, sessionID string) error {
	return releaseUserSessionScript.Run(
		ctx,
		r.client,
		[]string{userSessionKey(username)},
		sessionID,
	).Err()
}

func userSessionKey(username string) string {
	return "ms-usuarios:active-session:" + username
}
