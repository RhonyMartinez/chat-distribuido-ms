package services

import (
	"context"
	"errors"
	"testing"

	"unichat/sistema-externo/dto"
	"unichat/sistema-externo/entities"
	"unichat/sistema-externo/repositories"
)

type recordingNotifier struct {
	calls int
	err   error
}

func (n *recordingNotifier) Send(_ context.Context, _ entities.Event) error {
	n.calls++
	return n.err
}

func TestReceiveForwardsNewEventOnce(t *testing.T) {
	notifier := &recordingNotifier{}
	service := NewWebhookService(repositories.NewMemoryEventRepository(), notifier)
	event := dto.WebhookEvent{EventID: "evt-once", Sala: "general", Mensaje: "hola"}

	for attempt := 0; attempt < 2; attempt++ {
		created, err := service.Receive(context.Background(), event)
		if err != nil {
			t.Fatalf("receive attempt %d: %v", attempt+1, err)
		}
		if created != (attempt == 0) {
			t.Errorf("created on attempt %d = %t", attempt+1, created)
		}
	}
	if notifier.calls != 1 {
		t.Errorf("Discord sends = %d, want 1", notifier.calls)
	}
	if events := service.List(); len(events) != 1 {
		t.Errorf("stored events = %d, want 1", len(events))
	}
}

func TestReceiveDoesNotStoreEventWhenDiscordFails(t *testing.T) {
	notifier := &recordingNotifier{err: errors.New("Discord webhook returned HTTP 429")}
	service := NewWebhookService(repositories.NewMemoryEventRepository(), notifier)
	event := dto.WebhookEvent{EventID: "evt-retry", Sala: "general", Mensaje: "hola"}

	created, err := service.Receive(context.Background(), event)
	if created || err == nil {
		t.Fatalf("receive = (%t, %v), want delivery error without storing", created, err)
	}
	if events := service.List(); len(events) != 0 {
		t.Fatalf("stored events = %d, want 0 after failed delivery", len(events))
	}

	notifier.err = nil
	created, err = service.Receive(context.Background(), event)
	if err != nil || !created {
		t.Fatalf("retry receive = (%t, %v), want successful new event", created, err)
	}
	if notifier.calls != 2 {
		t.Errorf("Discord sends = %d, want retry after failure", notifier.calls)
	}
}
