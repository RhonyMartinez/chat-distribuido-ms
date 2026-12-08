package repositories

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"unichat/ms-salas/entities"
)

func TestPostgresRoomRepositoryPersistsRoomAndMembership(t *testing.T) {
	databaseURL := os.Getenv("MS_SALAS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set MS_SALAS_TEST_DATABASE_URL to run the PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open PostgreSQL pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping PostgreSQL: %v", err)
	}
	if err := MigrateRooms(ctx, pool); err != nil {
		t.Fatalf("migrate rooms schema: %v", err)
	}

	roomID := fmt.Sprintf("repository-test-%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "DELETE FROM rooms WHERE id = $1", roomID); err != nil {
		t.Fatalf("clean test room: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM rooms WHERE id = $1", roomID); err != nil {
			t.Errorf("clean test room: %v", err)
		}
		pool.Close()
	})

	repository := NewPostgresRoomRepository(pool)
	room := entities.Room{
		ID:                  roomID,
		Name:                roomID,
		Members:             []string{},
		NotificationsActive: true,
	}
	created, err := repository.Create(ctx, room)
	if err != nil || !created {
		t.Fatalf("create room = (%v, %v), want (true, nil)", created, err)
	}
	created, err = repository.Create(ctx, room)
	if err != nil || created {
		t.Fatalf("duplicate create = (%v, %v), want (false, nil)", created, err)
	}

	for attempt := 0; attempt < 2; attempt++ {
		joinedRoom, found, err := repository.Join(ctx, roomID, "ana")
		if err != nil || !found {
			t.Fatalf("join attempt %d = (%+v, %v, %v), want room found", attempt+1, joinedRoom, found, err)
		}
		if len(joinedRoom.Members) != 1 || joinedRoom.Members[0] != "ana" {
			t.Fatalf("members after join attempt %d = %v, want [ana]", attempt+1, joinedRoom.Members)
		}
	}

	secondPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open second PostgreSQL pool: %v", err)
	}
	defer secondPool.Close()
	persisted, found, err := NewPostgresRoomRepository(secondPool).Get(ctx, roomID)
	if err != nil || !found {
		t.Fatalf("get persisted room = (%+v, %v, %v), want room found", persisted, found, err)
	}
	if !persisted.NotificationsActive || len(persisted.Members) != 1 || persisted.Members[0] != "ana" {
		t.Fatalf("persisted room = %+v, want notifications active and member ana", persisted)
	}

	rooms, err := repository.List(ctx)
	if err != nil {
		t.Fatalf("list rooms: %v", err)
	}
	found = false
	for _, listedRoom := range rooms {
		if listedRoom.ID == roomID {
			found = true
			if len(listedRoom.Members) != 1 || listedRoom.Members[0] != "ana" {
				t.Fatalf("listed room members = %v, want [ana]", listedRoom.Members)
			}
		}
	}
	if !found {
		t.Fatalf("list did not contain persisted room %q", roomID)
	}
}
