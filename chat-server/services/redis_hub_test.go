package services

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestPublishPresenceSendsSnapshotToNewSubscriber(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Redis client: %v", err)
		}
	})

	hub := NewRedisHub(client)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	members := []string{"ana", "luis"}
	for _, member := range members {
		if err := client.Set(ctx, presenceKey(member), "online", PresenceTTL).Err(); err != nil {
			t.Fatal(err)
		}
	}

	existingSubscriber := hub.Subscribe(ctx, "sala")
	defer existingSubscriber.Close()
	if _, err := existingSubscriber.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	if err := hub.PublishPresenceIfChanged(ctx, "sala", members); err != nil {
		t.Fatal(err)
	}
	if _, err := existingSubscriber.ReceiveMessage(ctx); err != nil {
		t.Fatal(err)
	}

	newSubscriber := hub.Subscribe(ctx, "sala")
	defer newSubscriber.Close()
	if _, err := newSubscriber.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	if err := hub.PublishPresence(ctx, "sala", members); err != nil {
		t.Fatal(err)
	}

	message, err := newSubscriber.ReceiveMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var event roomPresenceEvent
	if err := json.Unmarshal([]byte(message.Payload), &event); err != nil {
		t.Fatal(err)
	}
	if event.Type != "presence" || event.Sala != "sala" {
		t.Fatalf("presence event = %#v; want type presence for sala", event)
	}
	if !reflect.DeepEqual(event.Usuarios, members) {
		t.Fatalf("online members = %v; want %v", event.Usuarios, members)
	}
}
