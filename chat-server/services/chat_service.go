package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"unichat/chat-server/entities"
	"unichat/chat-server/repositories"
)

var (
	ErrRoomNotFound        = errors.New("room not found")
	ErrNotRoomMember       = errors.New("user is not a member of the room")
	ErrInvalidMessage      = errors.New("message is invalid")
	ErrIdempotencyConflict = errors.New("clientMessageId was already used with a different message")
	ErrMessageBlocked      = errors.New("message blocked by content moderation")
)

type RoomDirectory interface {
	Get(context.Context, string) (entities.Room, error)
}

type EventPublisher interface {
	Publish(context.Context, entities.MessageEvent) error
}

type RoomBroadcaster interface {
	Publish(context.Context, string, []byte) error
}

type MessageKeyStore interface {
	Get(context.Context, string) (string, bool, error)
	SetIfAbsent(context.Context, string, string, time.Duration) (bool, error)
	Set(context.Context, string, string, time.Duration) error
	Delete(context.Context, string) error
}

type ChatService struct {
	rooms       RoomDirectory
	events      EventPublisher
	broadcaster RoomBroadcaster
	messageKeys MessageKeyStore
	moderator   MessageModerator
	instanceID  string
}

type roomMessage struct {
	Type      string `json:"type"`
	EventID   string `json:"eventId"`
	Sala      string `json:"sala"`
	Usuario   string `json:"usuario"`
	Mensaje   string `json:"mensaje"`
	Fecha     string `json:"fecha"`
	Notificar bool   `json:"notificar"`
	Instancia string `json:"instancia"`
}

type roomActivityFrame struct {
	Type    string `json:"type"`
	EventID string `json:"eventId"`
	Tipo    string `json:"tipo"`
	Sala    string `json:"sala"`
	Usuario string `json:"usuario"`
	Fecha   string `json:"fecha"`
}

type messageKeyRecord struct {
	Event       entities.MessageEvent `json:"event"`
	Fingerprint string                `json:"fingerprint"`
	Published   bool                  `json:"published"`
	Moderated   bool                  `json:"moderated"`
}

func NewChatService(rooms RoomDirectory, events EventPublisher, broadcaster RoomBroadcaster, keys MessageKeyStore, instanceID string, moderator MessageModerator) *ChatService {
	return &ChatService{rooms: rooms, events: events, broadcaster: broadcaster, messageKeys: keys, instanceID: instanceID, moderator: moderator}
}

func (s *ChatService) Room(ctx context.Context, roomID, username string) (entities.Room, error) {
	roomID = strings.TrimSpace(roomID)
	username = strings.TrimSpace(username)
	if roomID == "" || username == "" {
		return entities.Room{}, ErrInvalidMessage
	}
	room, err := s.rooms.Get(ctx, roomID)
	if errors.Is(err, repositories.ErrRoomNotFound) {
		return entities.Room{}, ErrRoomNotFound
	}
	if err != nil {
		return entities.Room{}, fmt.Errorf("load room: %w", err)
	}
	for _, member := range room.Members {
		if member == username {
			return room, nil
		}
	}
	return entities.Room{}, ErrNotRoomMember
}

func (s *ChatService) RecordRoomActivity(ctx context.Context, roomID, username, activityType string) error {
	roomID = strings.TrimSpace(roomID)
	username = strings.TrimSpace(username)
	if roomID == "" || username == "" ||
		(activityType != entities.EventTypeEntry && activityType != entities.EventTypeExit) {
		return ErrInvalidMessage
	}

	eventID, err := newUUID()
	if err != nil {
		return err
	}
	event := entities.MessageEvent{
		EventID: eventID,
		Tipo:    activityType,
		Sala:    roomID,
		Usuario: username,
		Fecha:   time.Now().UTC().Format(time.RFC3339Nano),
	}
	if err := s.events.Publish(ctx, event); err != nil {
		return fmt.Errorf("persist room activity event: %w", err)
	}

	realtime, err := json.Marshal(roomActivityFrame{
		Type:    "activity",
		EventID: event.EventID,
		Tipo:    event.Tipo,
		Sala:    event.Sala,
		Usuario: event.Usuario,
		Fecha:   event.Fecha,
	})
	if err != nil {
		return fmt.Errorf("encode room activity event: %w", err)
	}
	if err := s.broadcaster.Publish(ctx, roomID, realtime); err != nil {
		return fmt.Errorf("room activity persisted but realtime delivery failed: %w", err)
	}
	return nil
}

func (s *ChatService) SendMessage(ctx context.Context, roomID, username, clientMessageID, message string) (entities.MessageEvent, error) {
	roomID = strings.TrimSpace(roomID)
	username = strings.TrimSpace(username)
	clientMessageID = strings.TrimSpace(clientMessageID)
	message = strings.TrimSpace(message)
	if roomID == "" || username == "" || clientMessageID == "" || len(clientMessageID) > 128 ||
		message == "" || !utf8.ValidString(message) || utf8.RuneCountInString(message) > 2000 {
		return entities.MessageEvent{}, ErrInvalidMessage
	}
	room, err := s.Room(ctx, roomID, username)
	if err != nil {
		return entities.MessageEvent{}, err
	}
	event, key, published, err := s.eventForMessage(ctx, roomID, username, clientMessageID, message, room.NotificationsActive)
	if err != nil {
		return entities.MessageEvent{}, fmt.Errorf("reserve message idempotency key: %w", err)
	}
	if published {
		return event, nil
	}
	if s.moderator != nil {
		if err := s.moderateMessage(ctx, key, event.Mensaje); err != nil {
			if errors.Is(err, ErrMessageBlocked) {
				return entities.MessageEvent{}, err
			}
			return entities.MessageEvent{}, fmt.Errorf("moderate chat message: %w", err)
		}
	}
	if err := s.events.Publish(ctx, event); err != nil {
		return entities.MessageEvent{}, fmt.Errorf("persist chat event: %w", err)
	}
	value, found, err := s.messageKeys.Get(ctx, key)
	if err != nil {
		return event, fmt.Errorf("read message idempotency record: %w", err)
	}
	if !found {
		return event, errors.New("message idempotency record disappeared after publish")
	}
	var record messageKeyRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return event, fmt.Errorf("decode message idempotency record: %w", err)
	}
	record.Published = true
	encoded, err := json.Marshal(record)
	if err != nil {
		return event, fmt.Errorf("encode published message idempotency record: %w", err)
	}
	if err := s.messageKeys.Set(ctx, key, string(encoded), 24*time.Hour); err != nil {
		return event, fmt.Errorf("mark message as published: %w", err)
	}
	realtime, err := json.Marshal(roomMessage{
		Type:      "message",
		EventID:   event.EventID,
		Sala:      event.Sala,
		Usuario:   event.Usuario,
		Mensaje:   event.Mensaje,
		Fecha:     event.Fecha,
		Notificar: event.Notificar,
		Instancia: s.instanceID,
	})
	if err != nil {
		return entities.MessageEvent{}, fmt.Errorf("encode realtime message: %w", err)
	}
	if err := s.broadcaster.Publish(ctx, roomID, realtime); err != nil {
		return event, fmt.Errorf("message persisted but realtime delivery failed: %w", err)
	}
	log.Printf("instance=%s redis_pubsub published room=%q eventId=%q", s.instanceID, roomID, event.EventID)
	return event, nil
}

func (s *ChatService) moderateMessage(ctx context.Context, key, message string) error {
	value, found, err := s.messageKeys.Get(ctx, key)
	if err != nil {
		return fmt.Errorf("read message moderation record: %w", err)
	}
	if !found {
		return errors.New("message idempotency record disappeared before moderation")
	}
	var record messageKeyRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return fmt.Errorf("decode message moderation record: %w", err)
	}
	if record.Moderated {
		return nil
	}

	allowed, err := s.moderator.Moderate(ctx, message)
	if err != nil {
		log.Printf("Gemini moderation unavailable; allowing message (fail-open): %v", err)
	} else if !allowed {
		if err := s.messageKeys.Delete(ctx, key); err != nil {
			return fmt.Errorf("release blocked message idempotency key: %w", err)
		}
		return ErrMessageBlocked
	}

	record.Moderated = true
	encoded, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode moderation result: %w", err)
	}
	if err := s.messageKeys.Set(ctx, key, string(encoded), 24*time.Hour); err != nil {
		return fmt.Errorf("save moderation result: %w", err)
	}
	return nil
}

func (s *ChatService) eventForMessage(ctx context.Context, room, username, clientMessageID, message string, notify bool) (entities.MessageEvent, string, bool, error) {
	hash := sha256.Sum256([]byte(room + "\x00" + username + "\x00" + clientMessageID))
	key := "chat:message-id:" + hex.EncodeToString(hash[:])
	fingerprintHash := sha256.Sum256([]byte(message))
	fingerprint := hex.EncodeToString(fingerprintHash[:])
	value, found, err := s.messageKeys.Get(ctx, key)
	if err != nil {
		return entities.MessageEvent{}, "", false, err
	}
	if found {
		event, published, err := decodeMessageRecord(value, fingerprint)
		return event, key, published, err
	}
	eventID, err := newUUID()
	if err != nil {
		return entities.MessageEvent{}, "", false, err
	}
	record := messageKeyRecord{
		Event: entities.MessageEvent{
			EventID:   eventID,
			Tipo:      entities.EventTypeMessage,
			Sala:      room,
			Usuario:   username,
			Mensaje:   message,
			Fecha:     time.Now().UTC().Format(time.RFC3339Nano),
			Notificar: notify,
		},
		Fingerprint: fingerprint,
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return entities.MessageEvent{}, "", false, fmt.Errorf("encode idempotency record: %w", err)
	}
	created, err := s.messageKeys.SetIfAbsent(ctx, key, string(encoded), 24*time.Hour)
	if err != nil {
		return entities.MessageEvent{}, "", false, err
	}
	if created {
		return record.Event, key, false, nil
	}
	value, found, err = s.messageKeys.Get(ctx, key)
	if err != nil {
		return entities.MessageEvent{}, "", false, err
	}
	if !found {
		return entities.MessageEvent{}, "", false, errors.New("idempotency record disappeared during reservation")
	}
	event, published, err := decodeMessageRecord(value, fingerprint)
	return event, key, published, err
}

func decodeMessageRecord(value, fingerprint string) (entities.MessageEvent, bool, error) {
	var record messageKeyRecord
	if err := json.Unmarshal([]byte(value), &record); err != nil {
		return entities.MessageEvent{}, false, fmt.Errorf("decode idempotency record: %w", err)
	}
	if record.Fingerprint != fingerprint {
		return entities.MessageEvent{}, false, ErrIdempotencyConflict
	}
	return record.Event, record.Published, nil
}

func newUUID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate event ID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(id[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}
