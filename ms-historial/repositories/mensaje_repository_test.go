package repositories

import (
	"context"
	"testing"

	"unichat/ms-historial/entities"
)

func TestMemoryMessageRepositoryOrderDuplicatesAndRooms(t *testing.T) {
	repository := NewMemoryMessageRepository()
	first := entities.Message{EventID: "event-1", Sala: "general", Mensaje: "primero"}
	second := entities.Message{EventID: "event-2", Sala: "general", Mensaje: "segundo"}
	otherRoom := entities.Message{EventID: "event-3", Sala: "privada", Mensaje: "otro"}

	if saved, _ := repository.Save(context.Background(), first); !saved {
		t.Fatal("Save returned false for a new event")
	}
	if saved, _ := repository.Save(context.Background(), second); !saved {
		t.Fatal("Save returned false for a new event")
	}
	if saved, _ := repository.Save(context.Background(), otherRoom); !saved {
		t.Fatal("Save returned false for a new event")
	}
	if saved, _ := repository.Save(context.Background(), first); saved {
		t.Fatal("Save returned true for a duplicate eventId")
	}

	general, total, _ := repository.PageByRoom(context.Background(), "general", 1, 50)
	if total != 2 || len(general) != 2 || general[0].EventID != "event-1" || general[1].EventID != "event-2" {
		t.Fatalf("general messages = %+v, want event-1 then event-2", general)
	}
	private, _, _ := repository.PageByRoom(context.Background(), "privada", 1, 50)
	if len(private) != 1 || private[0].EventID != "event-3" {
		t.Fatalf("private messages = %+v, want event-3", private)
	}
	if empty, _, _ := repository.PageByRoom(context.Background(), "sin-mensajes", 1, 50); empty == nil || len(empty) != 0 {
		t.Fatalf("empty room messages = %#v, want non-nil empty slice", empty)
	}
}
