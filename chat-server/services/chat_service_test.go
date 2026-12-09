package services

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"unichat/chat-server/entities"
	"unichat/chat-server/repositories"
)

type fakeRoomDirectory struct {
	room entities.Room
	err  error
}

func (f fakeRoomDirectory) Get(context.Context, string) (entities.Room, error) {
	return f.room, f.err
}

type fakeEventPublisher struct {
	events []entities.MessageEvent
}

func (f *fakeEventPublisher) Publish(_ context.Context, event entities.MessageEvent) error {
	f.events = append(f.events, event)
	return nil
}

type fakeRoomBroadcaster struct {
	room     string
	messages [][]byte
}

func (f *fakeRoomBroadcaster) Publish(_ context.Context, room string, message []byte) error {
	f.room = room
	f.messages = append(f.messages, append([]byte(nil), message...))
	return nil
}

type fakeMessageKeyStore struct {
	mu     sync.Mutex
	values map[string]string
}

func (f *fakeMessageKeyStore) Get(_ context.Context, key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, exists := f.values[key]
	return value, exists, nil
}

func (f *fakeMessageKeyStore) SetIfAbsent(_ context.Context, key, value string, ttl time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.values == nil {
		f.values = make(map[string]string)
	}
	if _, exists := f.values[key]; exists {
		return false, nil
	}
	if ttl != 24*time.Hour {
		return false, errors.New("unexpected idempotency TTL")
	}
	f.values[key] = value
	return true, nil
}

func (f *fakeMessageKeyStore) Set(_ context.Context, key, value string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[key] = value
	return nil
}

func (f *fakeMessageKeyStore) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.values, key)
	return nil
}

func TestSendMessagePublishesStableEventWithRoomPreference(t *testing.T) {
	events := &fakeEventPublisher{}
	realtime := &fakeRoomBroadcaster{}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{
			ID: "general", Members: []string{"ana"}, NotificationsActive: true,
		}},
		events,
		realtime,
		&fakeMessageKeyStore{},
		"chat-server-2",
		nil,
	)

	first, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "hola")
	if err != nil {
		t.Fatal(err)
	}
	retry, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "hola")
	if err != nil {
		t.Fatal(err)
	}
	if first.EventID == "" || retry.EventID != first.EventID || retry.Fecha != first.Fecha || !retry.Notificar {
		t.Fatalf("replayed event changed: first=%#v retry=%#v", first, retry)
	}
	if first.Tipo != entities.EventTypeMessage {
		t.Fatalf("message type = %q, want %q", first.Tipo, entities.EventTypeMessage)
	}
	if len(events.events) != 1 || events.events[0] != first {
		t.Fatalf("idempotent retry published again: %#v", events.events)
	}
	if realtime.room != "general" || len(realtime.messages) != 1 {
		t.Fatalf("realtime publication = room %q, messages %d", realtime.room, len(realtime.messages))
	}
}

func TestRecordRoomActivityPersistsAndBroadcastsEntryAndExit(t *testing.T) {
	events := &fakeEventPublisher{}
	realtime := &fakeRoomBroadcaster{}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{ID: "general", Members: []string{"ana"}}},
		events,
		realtime,
		&fakeMessageKeyStore{},
		"chat-server-1",
		nil,
	)

	for _, activityType := range []string{entities.EventTypeEntry, entities.EventTypeExit} {
		if err := service.RecordRoomActivity(context.Background(), "general", "ana", activityType); err != nil {
			t.Fatalf("RecordRoomActivity(%q): %v", activityType, err)
		}
	}
	if len(events.events) != 2 || len(realtime.messages) != 2 {
		t.Fatalf("persisted/broadcast events = %d/%d, want 2/2", len(events.events), len(realtime.messages))
	}
	for i, expectedType := range []string{entities.EventTypeEntry, entities.EventTypeExit} {
		if events.events[i].Tipo != expectedType || events.events[i].EventID == "" || events.events[i].Notificar {
			t.Errorf("persisted event %d = %+v, want activity type %q with notifications disabled", i, events.events[i], expectedType)
		}
		var realtimeEvent roomActivityFrame
		if err := json.Unmarshal(realtime.messages[i], &realtimeEvent); err != nil {
			t.Fatalf("decode realtime activity %d: %v", i, err)
		}
		if realtimeEvent.Type != "activity" || realtimeEvent.Tipo != expectedType || realtimeEvent.EventID != events.events[i].EventID {
			t.Errorf("realtime activity %d = %+v, want type %q and matching eventId", i, realtimeEvent, expectedType)
		}
	}
}

func TestSendMessageRetryRepublishesWhenInitialPersistenceFailed(t *testing.T) {
	publisher := &failOncePublisher{}
	moderator := &fakeModerator{allowed: true}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{ID: "general", Members: []string{"ana"}}},
		publisher,
		&fakeRoomBroadcaster{},
		&fakeMessageKeyStore{},
		"chat-server-1",
		moderator,
	)
	if _, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "hola"); err == nil {
		t.Fatal("first publish unexpectedly succeeded")
	}
	retry, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "hola")
	if err != nil {
		t.Fatal(err)
	}
	if len(publisher.events) != 2 || publisher.events[0].EventID != publisher.events[1].EventID || publisher.events[1] != retry {
		t.Fatalf("retry did not reuse its reserved event: %#v", publisher.events)
	}
	if moderator.calls != 1 {
		t.Fatalf("moderation calls = %d, want one call across publish retry", moderator.calls)
	}
}

type failOncePublisher struct {
	events []entities.MessageEvent
}

func (p *failOncePublisher) Publish(_ context.Context, event entities.MessageEvent) error {
	p.events = append(p.events, event)
	if len(p.events) == 1 {
		return errors.New("temporary RabbitMQ failure")
	}
	return nil
}

func TestSendMessageRejectsKeyReuseWithDifferentContent(t *testing.T) {
	events := &fakeEventPublisher{}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{ID: "general", Members: []string{"ana"}}},
		events,
		&fakeRoomBroadcaster{},
		&fakeMessageKeyStore{},
		"chat-server-1",
		nil,
	)
	if _, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "hola"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "otro"); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("reuse with changed message error = %v, want ErrIdempotencyConflict", err)
	}
	if len(events.events) != 1 {
		t.Fatalf("changed message was published: %d event(s)", len(events.events))
	}
}

func TestSendMessageRequiresRoomMembership(t *testing.T) {
	events := &fakeEventPublisher{}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{ID: "general", Members: []string{"ana"}}},
		events,
		&fakeRoomBroadcaster{},
		&fakeMessageKeyStore{},
		"chat-server-1",
		nil,
	)
	if _, err := service.SendMessage(context.Background(), "general", "luis", "client-msg-1", "hola"); !errors.Is(err, ErrNotRoomMember) {
		t.Fatalf("non-member error = %v, want ErrNotRoomMember", err)
	}
	if len(events.events) != 0 {
		t.Fatalf("non-member message was published: %d event(s)", len(events.events))
	}
}

func TestRoomMapsMissingDirectoryRoom(t *testing.T) {
	service := NewChatService(
		fakeRoomDirectory{err: repositories.ErrRoomNotFound},
		&fakeEventPublisher{},
		&fakeRoomBroadcaster{},
		&fakeMessageKeyStore{},
		"chat-server-1",
		nil,
	)
	if _, err := service.Room(context.Background(), "missing", "ana"); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("missing room error = %v, want ErrRoomNotFound", err)
	}
}

type fakeModerator struct {
	allowed bool
	err     error
	calls   int
}

func (f *fakeModerator) Moderate(context.Context, string) (bool, error) {
	f.calls++
	return f.allowed, f.err
}

func TestSendMessageBlocksClearModerationRejectionBeforePublishing(t *testing.T) {
	events := &fakeEventPublisher{}
	realtime := &fakeRoomBroadcaster{}
	keys := &fakeMessageKeyStore{}
	moderator := &fakeModerator{allowed: false}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{ID: "general", Members: []string{"ana"}}},
		events,
		realtime,
		keys,
		"chat-server-1",
		moderator,
	)

	if _, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "mensaje sintético"); !errors.Is(err, ErrMessageBlocked) {
		t.Fatalf("SendMessage error = %v, want ErrMessageBlocked", err)
	}
	if len(events.events) != 0 || len(realtime.messages) != 0 {
		t.Fatalf("blocked message reached publisher/broadcaster: %d/%d", len(events.events), len(realtime.messages))
	}
	if moderator.calls != 1 || len(keys.values) != 0 {
		t.Fatalf("moderation calls/reservations = %d/%d, want 1/0", moderator.calls, len(keys.values))
	}
}

func TestSendMessageFailsOpenWhenModerationFails(t *testing.T) {
	events := &fakeEventPublisher{}
	realtime := &fakeRoomBroadcaster{}
	moderator := &fakeModerator{err: errors.New("synthetic Gemini outage")}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{ID: "general", Members: []string{"ana"}}},
		events,
		realtime,
		&fakeMessageKeyStore{},
		"chat-server-1",
		moderator,
	)

	if _, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "mensaje sintético"); err != nil {
		t.Fatalf("SendMessage error = %v, want fail-open success", err)
	}
	if len(events.events) != 1 || len(realtime.messages) != 1 {
		t.Fatalf("fail-open message reached publisher/broadcaster %d/%d times, want once", len(events.events), len(realtime.messages))
	}
}

func TestSendMessageDoesNotModeratePublishedIdempotentRetryAgain(t *testing.T) {
	moderator := &fakeModerator{allowed: true}
	service := NewChatService(
		fakeRoomDirectory{room: entities.Room{ID: "general", Members: []string{"ana"}}},
		&fakeEventPublisher{},
		&fakeRoomBroadcaster{},
		&fakeMessageKeyStore{},
		"chat-server-1",
		moderator,
	)
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := service.SendMessage(context.Background(), "general", "ana", "client-msg-1", "mensaje sintético"); err != nil {
			t.Fatal(err)
		}
	}
	if moderator.calls != 1 {
		t.Fatalf("moderation calls = %d, want one call for the first publish", moderator.calls)
	}
}
