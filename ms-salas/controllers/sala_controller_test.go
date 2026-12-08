package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"unichat/ms-salas/entities"
	"unichat/ms-salas/repositories"
	"unichat/ms-salas/services"
)

func TestRoomNotificationPreferenceCanBeCreatedReadAndUpdated(t *testing.T) {
	router := newRoomTestRouter()

	created := performRoomRequest(t, router, http.MethodPost, "/api/salas", `{"name":"general","notificationsActive":true}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}
	var room entities.Room
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	if !room.NotificationsActive {
		t.Fatal("created room did not retain notificationsActive=true")
	}

	read := performRoomRequest(t, router, http.MethodGet, "/api/salas/general", "")
	if read.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d: %s", read.Code, http.StatusOK, read.Body)
	}
	if err := json.Unmarshal(read.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	if !room.NotificationsActive {
		t.Fatal("GET room did not expose notificationsActive=true")
	}

	updated := performRoomRequest(t, router, http.MethodPatch, "/api/salas/general/notificaciones", `{"notificationsActive":false}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("patch status = %d, want %d: %s", updated.Code, http.StatusOK, updated.Body)
	}
	if err := json.Unmarshal(updated.Body.Bytes(), &room); err != nil {
		t.Fatal(err)
	}
	if room.NotificationsActive {
		t.Fatal("PATCH room did not turn notifications off")
	}
}

func TestRoomNotificationPreferenceRequiresExplicitBoolean(t *testing.T) {
	router := newRoomTestRouter()

	response := performRoomRequest(t, router, http.MethodPatch, "/api/salas/missing/notificaciones", `{}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("patch status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body)
	}
}

func TestRoomNotificationsDefaultFalseAndSurviveJoin(t *testing.T) {
	router := newRoomTestRouter()
	created := performRoomRequest(t, router, http.MethodPost, "/api/salas", `{"name":"general"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}
	var room entities.Room
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatalf("decode created room: %v", err)
	}
	if room.NotificationsActive {
		t.Fatal("notificationsActive should default to false")
	}

	enabled := performRoomRequest(t, router, http.MethodPatch, "/api/salas/general/notificaciones", `{"notificationsActive":true}`)
	if enabled.Code != http.StatusOK {
		t.Fatalf("enable notifications status = %d, want %d: %s", enabled.Code, http.StatusOK, enabled.Body)
	}

	joined := performRoomRequest(t, router, http.MethodPost, "/api/salas/general/unirse", `{"username":"ana"}`)
	if joined.Code != http.StatusOK {
		t.Fatalf("join status = %d, want %d: %s", joined.Code, http.StatusOK, joined.Body)
	}
	if err := json.Unmarshal(joined.Body.Bytes(), &room); err != nil {
		t.Fatalf("decode joined room: %v", err)
	}
	if !room.NotificationsActive || len(room.Members) != 1 || room.Members[0] != "ana" {
		t.Fatalf("room after join = %+v, want notifications active and member ana", room)
	}
}

func TestRoomCreateListAndGet(t *testing.T) {
	router := newRoomTestRouter()
	created := performRoomRequest(t, router, http.MethodPost, "/api/salas", `{"name":"general"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}

	var room entities.Room
	if err := json.Unmarshal(created.Body.Bytes(), &room); err != nil {
		t.Fatalf("decode created room: %v", err)
	}
	if room.ID != "general" || room.Name != "general" || room.Members == nil || len(room.Members) != 0 {
		t.Fatalf("created room = %+v, want general with no members", room)
	}

	listed := performRoomRequest(t, router, http.MethodGet, "/api/salas", "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d: %s", listed.Code, http.StatusOK, listed.Body)
	}
	var list struct {
		Rooms []entities.Room `json:"rooms"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode room list: %v", err)
	}
	if len(list.Rooms) != 1 || list.Rooms[0].ID != "general" {
		t.Fatalf("listed rooms = %+v, want only general", list.Rooms)
	}

	read := performRoomRequest(t, router, http.MethodGet, "/api/salas/general", "")
	if read.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d: %s", read.Code, http.StatusOK, read.Body)
	}
	if err := json.Unmarshal(read.Body.Bytes(), &room); err != nil {
		t.Fatalf("decode room: %v", err)
	}
	if room.ID != "general" {
		t.Fatalf("room ID = %q, want general", room.ID)
	}
}

func TestRoomCreateRejectsDuplicateName(t *testing.T) {
	router := newRoomTestRouter()
	body := `{"name":"general"}`
	first := performRoomRequest(t, router, http.MethodPost, "/api/salas", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("first create status = %d, want %d: %s", first.Code, http.StatusCreated, first.Body)
	}

	duplicate := performRoomRequest(t, router, http.MethodPost, "/api/salas", body)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, want %d: %s", duplicate.Code, http.StatusConflict, duplicate.Body)
	}
}

func TestJoinAddsMemberOnlyOnce(t *testing.T) {
	router := newRoomTestRouter()
	created := performRoomRequest(t, router, http.MethodPost, "/api/salas", `{"name":"general"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}

	for attempt := 0; attempt < 2; attempt++ {
		joined := performRoomRequest(t, router, http.MethodPost, "/api/salas/general/unirse", `{"username":"ana"}`)
		if joined.Code != http.StatusOK {
			t.Fatalf("join attempt %d status = %d, want %d: %s", attempt+1, joined.Code, http.StatusOK, joined.Body)
		}
		var room entities.Room
		if err := json.Unmarshal(joined.Body.Bytes(), &room); err != nil {
			t.Fatalf("decode joined room: %v", err)
		}
		if len(room.Members) != 1 || room.Members[0] != "ana" {
			t.Fatalf("members after join attempt %d = %v, want [ana]", attempt+1, room.Members)
		}
	}
}

func TestGetAndJoinReturnNotFoundForMissingRoom(t *testing.T) {
	router := newRoomTestRouter()
	get := performRoomRequest(t, router, http.MethodGet, "/api/salas/missing", "")
	if get.Code != http.StatusNotFound {
		t.Fatalf("get missing room status = %d, want %d: %s", get.Code, http.StatusNotFound, get.Body)
	}

	join := performRoomRequest(t, router, http.MethodPost, "/api/salas/missing/unirse", `{"username":"ana"}`)
	if join.Code != http.StatusNotFound {
		t.Fatalf("join missing room status = %d, want %d: %s", join.Code, http.StatusNotFound, join.Body)
	}
}

func TestRoomListReturnsServiceUnavailableWhenStorageFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	controller := NewRoomController(services.NewRoomService(unavailableRoomRepository{}))
	controller.RegisterRoutes(router, func(c *gin.Context) { c.Next() })

	response := performRoomRequest(t, router, http.MethodGet, "/api/salas", "")
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("list status = %d, want %d: %s", response.Code, http.StatusServiceUnavailable, response.Body)
	}
}

type unavailableRoomRepository struct{}

func (unavailableRoomRepository) Create(context.Context, entities.Room) (bool, error) {
	return false, errors.New("database unavailable")
}

func (unavailableRoomRepository) List(context.Context) ([]entities.Room, error) {
	return nil, errors.New("database unavailable")
}

func (unavailableRoomRepository) Join(context.Context, string, string) (entities.Room, bool, error) {
	return entities.Room{}, false, errors.New("database unavailable")
}

func (unavailableRoomRepository) Get(context.Context, string) (entities.Room, bool, error) {
	return entities.Room{}, false, errors.New("database unavailable")
}

func (unavailableRoomRepository) SetNotificationsActive(context.Context, string, bool) (entities.Room, bool, error) {
	return entities.Room{}, false, errors.New("database unavailable")
}

func newRoomTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	controller := NewRoomController(services.NewRoomService(repositories.NewMemoryRoomRepository()))
	controller.RegisterRoutes(router, func(c *gin.Context) { c.Next() })
	return router
}

func performRoomRequest(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
