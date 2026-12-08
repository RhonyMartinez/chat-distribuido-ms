package consul

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegistrarDesdeEntornoRegistraDireccionYHealthcheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/v1/agent/service/register" {
			t.Errorf("solicitud inesperada: %s %s", r.Method, r.URL.Path)
		}
		var payload struct {
			ID      string
			Name    string
			Address string
			Port    int
			Check   struct {
				HTTP     string
				Interval string
				Timeout  string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decodificar registro: %v", err)
		}
		if payload.ID != "ms-salas-1" || payload.Name != "ms-salas" || payload.Address != "ms-salas" || payload.Port != 8080 {
			t.Errorf("payload de registro inesperado: %#v", payload)
		}
		if payload.Check.HTTP != "http://ms-salas:8080/health" || payload.Check.Interval != "2s" || payload.Check.Timeout != "1s" {
			t.Errorf("healthcheck inesperado: %#v", payload.Check)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	t.Setenv("CONSUL_ADDR", server.URL)
	t.Setenv("INSTANCE_ID", "ms-salas-1")
	t.Setenv("CONSUL_SERVICE_ADDRESS", "ms-salas")
	t.Setenv("PORT", "8080")

	if err := RegistrarDesdeEntorno(context.Background(), "ms-salas", "fallback"); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrarDesdeEntornoEsOpcionalFueraDeCompose(t *testing.T) {
	t.Setenv("CONSUL_ADDR", "")
	if err := RegistrarDesdeEntorno(context.Background(), "ms-salas", "ms-salas"); err != nil {
		t.Fatalf("registro sin Consul configurado devolvió error: %v", err)
	}
}
