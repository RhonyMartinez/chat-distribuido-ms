package services

import (
	"fmt"
	"testing"

	"unichat/ms-historial/entities"
	"unichat/ms-historial/repositories"
)

func newTestHistoryService() *HistoryService {
	return NewHistoryService(repositories.NewMemoryMessageRepository())
}

func TestProcesarMensajeValidDuplicateAndInvalid(t *testing.T) {
	service := newTestHistoryService()
	valid := []byte(`{"eventId":"evt-1","sala":"general","usuario":"ana","mensaje":"hola","fecha":"2026-12-08T15:04:05Z","notificar":true}`)
	if err := service.ProcesarMensaje(valid); err != nil {
		t.Fatalf("ProcesarMensaje(valid) error = %v", err)
	}
	if err := service.ProcesarMensaje(valid); err != nil {
		t.Fatalf("ProcesarMensaje(duplicate) error = %v", err)
	}
	messages := service.ListByRoom("general")
	if len(messages) != 1 || messages[0].EventID != "evt-1" || messages[0].Mensaje != "hola" {
		t.Fatalf("messages = %+v, want one decoded event", messages)
	}

	if err := service.ProcesarMensaje([]byte(`{"eventId":`)); err == nil {
		t.Fatal("ProcesarMensaje(invalid JSON) returned nil")
	}
	if err := service.ProcesarMensaje([]byte(`{"sala":"general"}`)); err == nil {
		t.Fatal("ProcesarMensaje(missing eventId) returned nil")
	}
}

func TestPageReturnsNewestWindowInChronologicalOrder(t *testing.T) {
	service := newTestHistoryService()
	for i := 1; i <= 120; i++ {
		message := entities.Message{EventID: fmt.Sprintf("evt-%03d", i), Sala: "general"}
		service.repository.Save(message)
	}

	pageOne, total := service.Page("general", 1, 50)
	if total != 120 || len(pageOne) != 50 {
		t.Fatalf("page 1 total/length = %d/%d, want 120/50", total, len(pageOne))
	}
	if pageOne[0].EventID != "evt-071" || pageOne[49].EventID != "evt-120" {
		t.Fatalf("page 1 range = %s..%s, want evt-071..evt-120", pageOne[0].EventID, pageOne[49].EventID)
	}

	pageThree, total := service.Page("general", 3, 50)
	if total != 120 || len(pageThree) != 20 {
		t.Fatalf("page 3 total/length = %d/%d, want 120/20", total, len(pageThree))
	}
	if pageThree[0].EventID != "evt-001" || pageThree[19].EventID != "evt-020" {
		t.Fatalf("page 3 range = %s..%s, want evt-001..evt-020", pageThree[0].EventID, pageThree[19].EventID)
	}
	if empty, emptyTotal := service.Page("unknown", 1, 50); empty == nil || len(empty) != 0 || emptyTotal != 0 {
		t.Fatalf("empty page/total = %#v/%d, want non-nil empty slice/0", empty, emptyTotal)
	}
}
