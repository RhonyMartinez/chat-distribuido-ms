package controllers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"unichat/ms-usuarios/dto"
	"unichat/ms-usuarios/repositories"
	"unichat/ms-usuarios/services"
)

func newUserControllerTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	controller := NewUserController(services.NewUserService(repositories.NewMemoryUserRepository()))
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
