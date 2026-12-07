package repositories

import (
	"testing"

	"unichat/ms-historial/entities"
)

func TestMemoryMessageRepositoryOrderDuplicatesAndRooms(t *testing.T) {
	repository := NewMemoryMessageRepository()
	first := entities.Message{EventID: "event-1", Sala: "general", Mensaje: "primero"}
	second := entities.Message{EventID: "event-2", Sala: "general", Mensaje: "segundo"}
	otherRoom := entities.Message{EventID: "event-3", Sala: "privada", Mensaje: "otro"}

	if !repository.Save(first) || !repository.Save(second) || !repository.Save(otherRoom) {
		t.Fatal("Save returned false for a new event")
	}
	if repository.Save(first) {
		t.Fatal("Save returned true for a duplicate eventId")
	}

	general := repository.ListByRoom("general")
	if len(general) != 2 || general[0].EventID != "event-1" || general[1].EventID != "event-2" {
		t.Fatalf("general messages = %+v, want event-1 then event-2", general)
	}
	private := repository.ListByRoom("privada")
	if len(private) != 1 || private[0].EventID != "event-3" {
		t.Fatalf("private messages = %+v, want event-3", private)
	}
	if empty := repository.ListByRoom("sin-mensajes"); empty == nil || len(empty) != 0 {
		t.Fatalf("empty room messages = %#v, want non-nil empty slice", empty)
	}
}
