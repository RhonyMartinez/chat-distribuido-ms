package controllers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"unichat/ms-salas/entities"
	"unichat/ms-salas/repositories"
	"unichat/ms-salas/services"
)

func TestRoomNotificationPreferenceCanBeCreatedReadAndUpdated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	service := services.NewRoomService(repositories.NewMemoryRoomRepository())
	controller := NewRoomController(service)
	controller.RegisterRoutes(router, func(c *gin.Context) { c.Next() })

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
	gin.SetMode(gin.TestMode)
	router := gin.New()
	controller := NewRoomController(services.NewRoomService(repositories.NewMemoryRoomRepository()))
	controller.RegisterRoutes(router, func(c *gin.Context) { c.Next() })

	response := performRoomRequest(t, router, http.MethodPatch, "/api/salas/missing/notificaciones", `{}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("patch status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body)
	}
}

func performRoomRequest(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
