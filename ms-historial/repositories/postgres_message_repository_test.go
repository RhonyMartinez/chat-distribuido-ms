package repositories

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"unichat/ms-historial/entities"
)

func TestPostgresMessageRepositoryPersistsDeduplicatesAndPages(t *testing.T) {
	databaseURL := os.Getenv("MS_HISTORIAL_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("MS_HISTORIAL_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := MigrateHistory(ctx, pool); err != nil {
		t.Fatal(err)
	}

	room := fmt.Sprintf("test-%d", time.Now().UnixNano())
	defer pool.Exec(ctx, "DELETE FROM history_messages WHERE room_id = $1", room)

	repository := NewPostgresMessageRepository(pool)
	for _, eventID := range []string{"event-1-" + room, "event-2-" + room, "event-3-" + room} {
		saved, err := repository.Save(ctx, entities.Message{EventID: eventID, Sala: room, Mensaje: eventID})
		if err != nil || !saved {
			t.Fatalf("Save(%q) = %v, %v; want saved", eventID, saved, err)
		}
	}
	if saved, err := repository.Save(ctx, entities.Message{EventID: "event-2-" + room, Sala: room}); err != nil || saved {
		t.Fatalf("duplicate Save() = %v, %v; want not saved", saved, err)
	}

	reopenedPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer reopenedPool.Close()
	reopenedRepository := NewPostgresMessageRepository(reopenedPool)
	firstPage, total, err := reopenedRepository.PageByRoom(ctx, room, 1, 2)
	if err != nil || total != 3 || len(firstPage) != 2 || firstPage[0].EventID != "event-2-"+room ||
		firstPage[1].EventID != "event-3-"+room || firstPage[0].Tipo != entities.EventTypeMessage {
		t.Fatalf("page 1 = %+v, total %d, err %v; want events 2..3 of 3", firstPage, total, err)
	}
	secondPage, total, err := reopenedRepository.PageByRoom(ctx, room, 2, 2)
	if err != nil || total != 3 || len(secondPage) != 1 || secondPage[0].EventID != "event-1-"+room {
		t.Fatalf("page 2 = %+v, total %d, err %v; want event 1 of 3", secondPage, total, err)
	}
}
