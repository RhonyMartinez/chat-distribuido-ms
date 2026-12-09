package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"unichat/sistema-externo/entities"
	"unichat/sistema-externo/repositories"
	"unichat/sistema-externo/services"

	"github.com/gin-gonic/gin"
)

func newTestRouter() *gin.Engine {
	return newTestRouterWithNotifier(nil)
}

func newTestRouterWithNotifier(notifier services.EventNotifier) *gin.Engine {
	router := gin.New()
	service := services.NewWebhookService(repositories.NewMemoryEventRepository(), notifier)
	NewWebhookController(service).RegisterRoutes(router)
	return router
}

type failingNotifier struct{}

func (failingNotifier) Send(context.Context, entities.Event) error {
	return errors.New("Discord delivery failed")
}

func postEvent(router http.Handler, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestReceiveNewEventReturnsAccepted(t *testing.T) {
	router := newTestRouter()
	response := postEvent(router, `{"eventId":"evt-1","sala":"general","usuario":"ana","mensaje":"hola","fecha":"2026-12-08T15:04:05Z","notificar":true}`)

	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	var result struct {
		EventID   string `json:"eventId"`
		Duplicate bool   `json:"duplicate"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.EventID != "evt-1" || result.Duplicate {
		t.Fatalf("response = %+v, want eventId evt-1 and duplicate false", result)
	}

	listResponse := httptest.NewRecorder()
	router.ServeHTTP(listResponse, httptest.NewRequest(http.MethodGet, "/webhook/events", nil))
	var list struct {
		Total  int              `json:"total"`
		Events []entities.Event `json:"events"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode events: %v", err)
	}
	if list.Total != 1 || len(list.Events) != 1 {
		t.Fatalf("list = %+v, want one event", list)
	}
	event := list.Events[0]
	if event.Sala != "general" || event.Usuario != "ana" || event.Mensaje != "hola" || event.Fecha != "2026-12-08T15:04:05Z" {
		t.Errorf("event fields = %+v, want Spanish contract values", event)
	}
	receivedAt, err := time.Parse(time.RFC3339, event.RecibidoEn)
	if err != nil || receivedAt.Location() != time.UTC {
		t.Errorf("recibidoEn = %q, want RFC3339 UTC", event.RecibidoEn)
	}
}

func TestListEmptyEventsReturnsEmptyArray(t *testing.T) {
	router := newTestRouter()
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/webhook/events", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var result struct {
		Total  int               `json:"total"`
		Events []json.RawMessage `json:"events"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Total != 0 || result.Events == nil || len(result.Events) != 0 {
		t.Fatalf("response = %+v, want total 0 and non-nil empty events array", result)
	}
}

func TestReceiveDuplicateEventIsStoredOnce(t *testing.T) {
	router := newTestRouter()
	body := `{"eventId":"evt-duplicate","sala":"general"}`
	first := postEvent(router, body)
	second := postEvent(router, body)
	if first.Code != http.StatusAccepted || second.Code != http.StatusAccepted {
		t.Fatalf("statuses = %d, %d; want %d for both", first.Code, second.Code, http.StatusAccepted)
	}
	var result struct {
		Duplicate bool `json:"duplicate"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode duplicate response: %v", err)
	}
	if !result.Duplicate {
		t.Fatal("second response duplicate = false, want true")
	}

	listResponse := httptest.NewRecorder()
	router.ServeHTTP(listResponse, httptest.NewRequest(http.MethodGet, "/webhook/events", nil))
	var list struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode event count: %v", err)
	}
	if list.Total != 1 {
		t.Fatalf("total = %d, want 1", list.Total)
	}
}

func TestReceiveWithoutEventIDReturnsBadRequest(t *testing.T) {
	response := postEvent(newTestRouter(), `{"sala":"general"}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestReceiveInvalidJSONReturnsBadRequest(t *testing.T) {
	response := postEvent(newTestRouter(), `{"eventId":`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestReceiveDiscordFailureReturnsRetryableStatus(t *testing.T) {
	response := postEvent(newTestRouterWithNotifier(failingNotifier{}), `{"eventId":"evt-discord-failed"}`)
	if response.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadGateway)
	}
}

func TestEventsKeepArrivalOrder(t *testing.T) {
	router := newTestRouter()
	for _, eventID := range []string{"evt-1", "evt-2", "evt-3"} {
		response := postEvent(router, `{"eventId":"`+eventID+`"}`)
		if response.Code != http.StatusAccepted {
			t.Fatalf("POST %s status = %d, want %d", eventID, response.Code, http.StatusAccepted)
		}
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/webhook/events", nil))
	var list struct {
		Total  int              `json:"total"`
		Events []entities.Event `json:"events"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode events: %v", err)
	}
	if list.Total != 3 || len(list.Events) != 3 {
		t.Fatalf("list total/length = %d/%d, want 3/3", list.Total, len(list.Events))
	}
	for index, expectedID := range []string{"evt-1", "evt-2", "evt-3"} {
		if list.Events[index].EventID != expectedID {
			t.Errorf("events[%d].eventId = %q, want %q", index, list.Events[index].EventID, expectedID)
		}
	}
}

func TestPageEscapesMessageHTML(t *testing.T) {
	router := newTestRouter()
	if response := postEvent(router, `{"eventId":"evt-html","mensaje":"<script>alert(1)</script>"}`); response.Code != http.StatusAccepted {
		t.Fatalf("POST status = %d, want %d", response.Code, http.StatusAccepted)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	body := response.Body.String()
	if strings.Contains(body, `<script>alert(1)</script>`) {
		t.Fatal("HTML contains unescaped script payload")
	}
	if !strings.Contains(body, `&lt;script&gt;alert(1)&lt;/script&gt;`) {
		t.Fatal("HTML does not contain the escaped message")
	}
	if !strings.Contains(body, `http-equiv="refresh" content="3"`) {
		t.Fatal("page does not refresh every three seconds")
	}
}
