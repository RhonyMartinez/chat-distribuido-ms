package repositories

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestSessionClaimControlsOnlinePresence(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	})
	repository := NewRedisUserSessionRepository(client)
	ctx := context.Background()

	claimed, err := repository.Claim(ctx, "ana", "session-a")
	if err != nil {
		t.Fatal(err)
	}
	if !claimed {
		t.Fatal("first session claim was rejected")
	}
	if value, err := client.Get(ctx, userPresenceKey("ana")).Result(); err != nil || value != "online" {
		t.Fatalf("presence = %q, err = %v; want online", value, err)
	}
	if ttl := server.TTL(userPresenceKey("ana")); ttl != userSessionTTL {
		t.Fatalf("presence TTL = %s, want %s", ttl, userSessionTTL)
	}

	server.FastForward(20 * time.Second)
	claimed, err = repository.Claim(ctx, "ana", "session-b")
	if err != nil {
		t.Fatal(err)
	}
	if claimed {
		t.Fatal("second session replaced the current session")
	}
	if err := repository.Release(ctx, "ana", "session-b"); err != nil {
		t.Fatal(err)
	}
	if ttl := server.TTL(userPresenceKey("ana")); ttl != 10*time.Second {
		t.Fatalf("non-owner release changed presence TTL to %s, want 10s", ttl)
	}

	claimed, err = repository.Claim(ctx, "ana", "session-a")
	if err != nil {
		t.Fatal(err)
	}
	if !claimed {
		t.Fatal("current session could not renew its claim")
	}
	if ttl := server.TTL(userPresenceKey("ana")); ttl != userSessionTTL {
		t.Fatalf("renewed presence TTL = %s, want %s", ttl, userSessionTTL)
	}

	if err := repository.Release(ctx, "ana", "session-a"); err != nil {
		t.Fatal(err)
	}
	if server.Exists(userSessionKey("ana")) || server.Exists(userPresenceKey("ana")) {
		t.Fatal("session or presence key remains after owner release")
	}
}
