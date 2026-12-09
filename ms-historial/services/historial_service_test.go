package services

import (
	"context"
	"fmt"
	"testing"

	"unichat/ms-historial/entities"
	"unichat/ms-historial/repositories"
)

func newTestHistoryService() *HistoryService {
	return NewHistoryService(repositories.NewMemoryMessageRepository())
}

func TestProcesarEventoValidDuplicateAndInvalid(t *testing.T) {
	service := newTestHistoryService()
	valid := []byte(`{"eventId":"evt-1","sala":"general","usuario":"ana","mensaje":"hola","fecha":"2026-12-08T15:04:05Z","notificar":true}`)
	if err := service.ProcesarEvento(context.Background(), valid); err != nil {
		t.Fatalf("ProcesarEvento(valid) error = %v", err)
	}
	if err := service.ProcesarEvento(context.Background(), valid); err != nil {
		t.Fatalf("ProcesarEvento(duplicate) error = %v", err)
	}
	messages, total, err := service.Page(context.Background(), "general", 1, 50)
	if err != nil || total != 1 || len(messages) != 1 || messages[0].EventID != "evt-1" ||
		messages[0].Mensaje != "hola" || messages[0].Tipo != entities.EventTypeMessage {
		t.Fatalf("messages = %+v, want one decoded event", messages)
	}

	entry := []byte(`{"eventId":"evt-2","tipo":"entrada","sala":"general","usuario":"luis","fecha":"2026-12-08T15:05:00Z"}`)
	if err := service.ProcesarEvento(context.Background(), entry); err != nil {
		t.Fatalf("ProcesarEvento(room entry) error = %v", err)
	}
	messages, total, err = service.Page(context.Background(), "general", 1, 50)
	if err != nil || total != 2 || len(messages) != 2 || messages[1].Tipo != entities.EventTypeEntry {
		t.Fatalf("messages = %+v, total %d, err %v; want message and room entry", messages, total, err)
	}
	if err := service.ProcesarEvento(context.Background(), []byte(`{"eventId":`)); err == nil {
		t.Fatal("ProcesarEvento(invalid JSON) returned nil")
	}
	if err := service.ProcesarEvento(context.Background(), []byte(`{"sala":"general"}`)); err == nil {
		t.Fatal("ProcesarEvento(missing eventId) returned nil")
	}
	if err := service.ProcesarEvento(context.Background(), []byte(`{"eventId":"evt-3","tipo":"desconocido"}`)); err == nil {
		t.Fatal("ProcesarEvento(unknown type) returned nil")
	}
}

func TestPageReturnsNewestWindowInChronologicalOrder(t *testing.T) {
	service := newTestHistoryService()
	for i := 1; i <= 120; i++ {
		message := entities.Message{EventID: fmt.Sprintf("evt-%03d", i), Sala: "general"}
		if _, err := service.repository.Save(context.Background(), message); err != nil {
			t.Fatal(err)
		}
	}

	pageOne, total, err := service.Page(context.Background(), "general", 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total != 120 || len(pageOne) != 50 {
		t.Fatalf("page 1 total/length = %d/%d, want 120/50", total, len(pageOne))
	}
	if pageOne[0].EventID != "evt-071" || pageOne[49].EventID != "evt-120" {
		t.Fatalf("page 1 range = %s..%s, want evt-071..evt-120", pageOne[0].EventID, pageOne[49].EventID)
	}

	pageThree, total, err := service.Page(context.Background(), "general", 3, 50)
	if err != nil {
		t.Fatal(err)
	}
	if total != 120 || len(pageThree) != 20 {
		t.Fatalf("page 3 total/length = %d/%d, want 120/20", total, len(pageThree))
	}
	if pageThree[0].EventID != "evt-001" || pageThree[19].EventID != "evt-020" {
		t.Fatalf("page 3 range = %s..%s, want evt-001..evt-020", pageThree[0].EventID, pageThree[19].EventID)
	}
	if empty, emptyTotal, err := service.Page(context.Background(), "unknown", 1, 50); err != nil || empty == nil || len(empty) != 0 || emptyTotal != 0 {
		t.Fatalf("empty page/total = %#v/%d, want non-nil empty slice/0", empty, emptyTotal)
	}
}
