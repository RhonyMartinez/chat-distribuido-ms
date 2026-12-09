package services

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	PresenceTTL = 30 * time.Second
	TypingTTL   = 3 * time.Second
)

type RedisHub struct {
	client *redis.Client
}

type roomPresenceEvent struct {
	Type     string   `json:"type"`
	Sala     string   `json:"sala"`
	Usuarios []string `json:"usuarios"`
}

func NewRedisHub(client *redis.Client) *RedisHub {
	return &RedisHub{client: client}
}

func (h *RedisHub) Subscribe(ctx context.Context, room string) *redis.PubSub {
	return h.client.Subscribe(ctx, roomChannel(room))
}

func (h *RedisHub) Publish(ctx context.Context, room string, payload []byte) error {
	if err := h.client.Publish(ctx, roomChannel(room), payload).Err(); err != nil {
		return fmt.Errorf("publish room event to Redis: %w", err)
	}
	return nil
}

func (h *RedisHub) MarkOnline(ctx context.Context, username, instanceID string) error {
	if err := h.client.Set(ctx, presenceKey(username), instanceID, PresenceTTL).Err(); err != nil {
		return fmt.Errorf("refresh user presence: %w", err)
	}
	return nil
}

func (h *RedisHub) MarkOffline(ctx context.Context, username string) error {
	if err := h.client.Del(ctx, presenceKey(username)).Err(); err != nil {
		return fmt.Errorf("remove user presence: %w", err)
	}
	return nil
}

func (h *RedisHub) OnlineMembers(ctx context.Context, members []string) ([]string, error) {
	if len(members) == 0 {
		return []string{}, nil
	}
	keys := make([]string, len(members))
	for i, member := range members {
		keys[i] = presenceKey(member)
	}
	values, err := h.client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("read room presence: %w", err)
	}
	online := make([]string, 0, len(members))
	for i, value := range values {
		if value != nil {
			online = append(online, members[i])
		}
	}
	return online, nil
}

func (h *RedisHub) PublishPresenceIfChanged(ctx context.Context, room string, members []string) error {
	roomMembersKey := presenceRoomMembersKey(room)
	if len(members) > 0 {
		memberValues := make([]interface{}, len(members))
		for i, member := range members {
			memberValues[i] = member
		}
		if err := h.client.SAdd(ctx, roomMembersKey, memberValues...).Err(); err != nil {
			return fmt.Errorf("track room presence members: %w", err)
		}
		if err := h.client.Expire(ctx, roomMembersKey, PresenceTTL).Err(); err != nil {
			return fmt.Errorf("refresh room presence members: %w", err)
		}
	}
	knownMembers, err := h.client.SMembers(ctx, roomMembersKey).Result()
	if err != nil {
		return fmt.Errorf("read tracked room presence members: %w", err)
	}
	online, err := h.OnlineMembers(ctx, knownMembers)
	if err != nil {
		return err
	}
	sort.Strings(online)

	state, err := json.Marshal(online)
	if err != nil {
		return fmt.Errorf("encode room presence state: %w", err)
	}
	payload, err := json.Marshal(roomPresenceEvent{Type: "presence", Sala: room, Usuarios: online})
	if err != nil {
		return fmt.Errorf("encode room presence event: %w", err)
	}

	const script = `
local previous = redis.call("GET", KEYS[1])
if previous == ARGV[1] then
  redis.call("EXPIRE", KEYS[1], ARGV[2])
  return 0
end
redis.call("SET", KEYS[1], ARGV[1], "EX", ARGV[2])
redis.call("PUBLISH", ARGV[3], ARGV[4])
return 1
`
	if err := h.client.Eval(
		ctx,
		script,
		[]string{presenceSnapshotKey(room)},
		string(state),
		int(PresenceTTL.Seconds()),
		roomChannel(room),
		string(payload),
	).Err(); err != nil {
		return fmt.Errorf("publish changed room presence: %w", err)
	}
	return nil
}

func (h *RedisHub) PublishTyping(ctx context.Context, room, username string) error {
	if err := h.client.Set(ctx, typingKey(room, username), "1", TypingTTL).Err(); err != nil {
		return fmt.Errorf("refresh typing state: %w", err)
	}
	payload, err := json.Marshal(map[string]string{"type": "typing", "sala": room, "usuario": username})
	if err != nil {
		return fmt.Errorf("encode typing event: %w", err)
	}
	return h.Publish(ctx, room, payload)
}

func roomChannel(room string) string {
	return "chat:sala:" + room
}

func presenceKey(username string) string {
	return "presence:" + username
}

func presenceSnapshotKey(room string) string {
	return "presence:room:" + room
}

func presenceRoomMembersKey(room string) string {
	return "presence:room-members:" + room
}

func typingKey(room, username string) string {
	return "typing:" + room + ":" + username
}
