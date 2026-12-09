package controllers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"unichat/ms-historial/entities"
	"unichat/ms-historial/repositories"
	"unichat/ms-historial/services"

	"github.com/gin-gonic/gin"
)

type decodedHistoryResponse struct {
	Sala         string             `json:"sala"`
	Pagina       int                `json:"pagina"`
	Limite       int                `json:"limite"`
	Total        int                `json:"total"`
	TotalPaginas int                `json:"totalPaginas"`
	Mensajes     []entities.Message `json:"mensajes"`
}

func newHistoryTestRouter(t *testing.T, count int) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	repository := repositories.NewMemoryMessageRepository()
	for i := 1; i <= count; i++ {
		if _, err := repository.Save(context.Background(), entities.Message{EventID: fmt.Sprintf("evt-%03d", i), Sala: "general"}); err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	NewHistoryController(services.NewHistoryService(repository)).RegisterRoutes(router)
	return router
}

func requestHistory(router http.Handler, target string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	return response
}

func TestHistoryControllerPaginationRoute(t *testing.T) {
	router := newHistoryTestRouter(t, 120)
	response := requestHistory(router, "/api/historial/general?pagina=1&limite=2")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var result decodedHistoryResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Sala != "general" || result.Pagina != 1 || result.Limite != 2 || result.Total != 120 || result.TotalPaginas != 60 || len(result.Mensajes) != 2 {
		t.Fatalf("response = %+v, want general page 1, limit 2, total 120, 60 pages", result)
	}
	if result.Mensajes[0].EventID != "evt-119" || result.Mensajes[1].EventID != "evt-120" {
		t.Fatalf("messages = %+v, want evt-119 then evt-120", result.Mensajes)
	}
}

func TestHistoryControllerLimitIsCappedAt100(t *testing.T) {
	response := requestHistory(newHistoryTestRouter(t, 120), "/api/historial/general?limite=101")
	var result decodedHistoryResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Code != http.StatusOK || result.Limite != 100 || len(result.Mensajes) != 100 {
		t.Fatalf("status/limit/message count = %d/%d/%d, want 200/100/100", response.Code, result.Limite, len(result.Mensajes))
	}
}

func TestHistoryControllerEmptyRoomReturnsEmptyArray(t *testing.T) {
	response := requestHistory(newHistoryTestRouter(t, 0), "/api/historial/desconocida")
	var result decodedHistoryResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Code != http.StatusOK || result.Total != 0 || result.Mensajes == nil || len(result.Mensajes) != 0 {
		t.Fatalf("response = %+v, want HTTP 200 and empty mensajes array", result)
	}
}

func TestHistoryControllerRejectsInvalidQueryParameters(t *testing.T) {
	for _, target := range []string{
		"/api/historial/general?pagina=abc",
		"/api/historial/general?pagina=0",
		"/api/historial/general?limite=nope",
		"/api/historial/general?limite=-1",
	} {
		response := requestHistory(newHistoryTestRouter(t, 0), target)
		if response.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want %d", target, response.Code, http.StatusBadRequest)
		}
	}
}
