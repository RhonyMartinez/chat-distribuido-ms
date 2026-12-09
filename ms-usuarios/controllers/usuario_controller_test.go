package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"unichat/ms-usuarios/dto"
	"unichat/ms-usuarios/repositories"
	"unichat/ms-usuarios/services"
)

type testUserSessionStore struct {
	mu       sync.Mutex
	sessions map[string]string
}

func newTestUserSessionStore() *testUserSessionStore {
	return &testUserSessionStore{sessions: make(map[string]string)}
}

func (s *testUserSessionStore) Claim(_ context.Context, username, sessionID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.sessions[username]
	if current != "" && current != sessionID {
		return false, nil
	}
	s.sessions[username] = sessionID
	return true, nil
}

func (s *testUserSessionStore) Release(_ context.Context, username, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions[username] == sessionID {
		delete(s.sessions, username)
	}
	return nil
}

func newUserControllerTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	controller := NewUserController(services.NewUserService(repositories.NewMemoryUserRepository()), newTestUserSessionStore())
	controller.RegisterRoutes(router, func(c *gin.Context) { c.Next() })
	return router
}

func performUserRequest(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestRegisterReturnsCreatedAndRejectsDuplicate(t *testing.T) {
	router := newUserControllerTestRouter()
	body := `{"username":"ana"}`

	first := performUserRequest(router, http.MethodPost, "/api/usuarios", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("first registration status = %d, want %d: %s", first.Code, http.StatusCreated, first.Body)
	}
	var result dto.UserResponse
	if err := json.Unmarshal(first.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode registration response: %v", err)
	}
	if result.Username != "ana" {
		t.Fatalf("registered username = %q, want ana", result.Username)
	}

	duplicate := performUserRequest(router, http.MethodPost, "/api/usuarios", body)
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate registration status = %d, want %d: %s", duplicate.Code, http.StatusConflict, duplicate.Body)
	}
}

func TestRegisterRejectsInvalidUsername(t *testing.T) {
	router := newUserControllerTestRouter()
	for _, body := range []string{
		`{}`,
		`{"username":""}`,
		`{"username":"   "}`,
		`{"username":`,
	} {
		response := performUserRequest(router, http.MethodPost, "/api/usuarios", body)
		if response.Code != http.StatusBadRequest {
			t.Errorf("registration with body %q status = %d, want %d", body, response.Code, http.StatusBadRequest)
		}
	}
}

func TestFindReturnsExistingUserAndInstance(t *testing.T) {
	t.Setenv("INSTANCE_ID", "ms-usuarios-test")
	router := newUserControllerTestRouter()
	created := performUserRequest(router, http.MethodPost, "/api/usuarios", `{"username":"ana"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("registration status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}

	response := performUserRequest(router, http.MethodGet, "/api/usuarios/ana", "")
	if response.Code != http.StatusOK {
		t.Fatalf("lookup status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
	}
	var result struct {
		User     dto.UserResponse `json:"user"`
		Instance string           `json:"instance"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode lookup response: %v", err)
	}
	if result.User.Username != "ana" || result.Instance != "ms-usuarios-test" {
		t.Fatalf("lookup response = %+v, want user ana from ms-usuarios-test", result)
	}
}

func TestFindReturnsNotFoundForMissingUser(t *testing.T) {
	response := performUserRequest(newUserControllerTestRouter(), http.MethodGet, "/api/usuarios/missing", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("lookup status = %d, want %d: %s", response.Code, http.StatusNotFound, response.Body)
	}
}

func TestUserSessionRejectsConcurrentSessionAndReleaseIsOwnerOnly(t *testing.T) {
	router := newUserControllerTestRouter()
	created := performUserRequest(router, http.MethodPost, "/api/usuarios", `{"username":"ana"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("registration status = %d, want %d: %s", created.Code, http.StatusCreated, created.Body)
	}

	claim := func(sessionID string) *httptest.ResponseRecorder {
		return performUserRequest(router, http.MethodPost, "/api/usuarios/ana/sesion", `{"sessionId":"`+sessionID+`"}`)
	}
	release := func(sessionID string) *httptest.ResponseRecorder {
		return performUserRequest(router, http.MethodDelete, "/api/usuarios/ana/sesion", `{"sessionId":"`+sessionID+`"}`)
	}

	if response := claim("tab-a"); response.Code != http.StatusNoContent {
		t.Fatalf("first claim status = %d, want %d: %s", response.Code, http.StatusNoContent, response.Body)
	}
	if response := claim("tab-a"); response.Code != http.StatusNoContent {
		t.Fatalf("same-session renewal status = %d, want %d: %s", response.Code, http.StatusNoContent, response.Body)
	}
	conflict := claim("tab-b")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("second-session claim status = %d, want %d: %s", conflict.Code, http.StatusConflict, conflict.Body)
	}
	var conflictBody struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(conflict.Body.Bytes(), &conflictBody); err != nil {
		t.Fatalf("decode session conflict: %v", err)
	}
	if conflictBody.Code != "session_active" {
		t.Fatalf("session conflict code = %q, want session_active", conflictBody.Code)
	}

	if response := release("tab-b"); response.Code != http.StatusNoContent {
		t.Fatalf("non-owner release status = %d, want %d: %s", response.Code, http.StatusNoContent, response.Body)
	}
	if response := claim("tab-b"); response.Code != http.StatusConflict {
		t.Fatalf("claim after non-owner release status = %d, want %d", response.Code, http.StatusConflict)
	}
	if response := release("tab-a"); response.Code != http.StatusNoContent {
		t.Fatalf("owner release status = %d, want %d: %s", response.Code, http.StatusNoContent, response.Body)
	}
	if response := claim("tab-b"); response.Code != http.StatusNoContent {
		t.Fatalf("claim after owner release status = %d, want %d: %s", response.Code, http.StatusNoContent, response.Body)
	}
}
