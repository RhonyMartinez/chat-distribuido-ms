package consul

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInstanciasSanasLeeYOrdenaResultados(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/health/service/ms-chat" || r.URL.Query().Get("passing") != "true" || r.URL.Query().Get("wait") != "30s" {
			t.Errorf("consulta inesperada a Consul: %s", r.URL.String())
		}
		w.Header().Set("X-Consul-Index", "14")
		_, _ = w.Write([]byte(`[
			{"Node":{"Address":"127.0.0.1"},"Service":{"ID":"chat-2","Address":"","Port":8082}},
			{"Node":{"Address":"127.0.0.1"},"Service":{"ID":"chat-1","Address":"127.0.0.2","Port":8081}}
		]`))
	}))
	defer server.Close()

	client, err := NuevoCliente(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	instances, index, err := client.InstanciasSanas(context.Background(), "ms-chat", 7)
	if err != nil {
		t.Fatal(err)
	}
	if index != 14 || len(instances) != 2 {
		t.Fatalf("InstanciasSanas = %v, index %d; se esperaban 2 instancias e index 14", instances, index)
	}
	if instances[0] != (Instancia{ID: "chat-1", URL: "http://127.0.0.2:8081"}) ||
		instances[1] != (Instancia{ID: "chat-2", URL: "http://127.0.0.1:8082"}) {
		t.Fatalf("instancias ordenadas inesperadas: %#v", instances)
	}
}

func TestRoundRobinYActualizacionDeInstancias(t *testing.T) {
	balancer := NuevoBalanceador(nil, "ms-usuarios")
	if _, err := balancer.Siguiente(); !errors.Is(err, ErrSinInstancias) {
		t.Fatalf("error sin instancias = %v, se esperaba ErrSinInstancias", err)
	}
	balancer.fijar([]Instancia{{ID: "usuarios-1"}, {ID: "usuarios-2"}})
	for i, want := range []string{"usuarios-1", "usuarios-2", "usuarios-1"} {
		got, err := balancer.Siguiente()
		if err != nil || got.ID != want {
			t.Fatalf("instancia %d = %q, %v; se esperaba %q", i, got.ID, err, want)
		}
	}
	balancer.fijar([]Instancia{{ID: "usuarios-2"}})
	for i := 0; i < 3; i++ {
		got, err := balancer.Siguiente()
		if err != nil || got.ID != "usuarios-2" {
			t.Fatalf("instancia después de detectar la caída = %q, %v", got.ID, err)
		}
	}
}

func TestInstanciasSanasRechazaRespuestaInvalida(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Consul-Index", "1")
		_, _ = w.Write([]byte(`[{"Node":{"Address":"127.0.0.1"},"Service":{"ID":"missing-port"}}]`))
	}))
	defer server.Close()
	client, err := NuevoCliente(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = client.InstanciasSanas(context.Background(), "ms-usuarios", 0)
	if err == nil || !strings.Contains(err.Error(), "incompleta") {
		t.Fatalf("error de respuesta incompleta = %v", err)
	}
}

func TestNuevoClienteValidaDireccion(t *testing.T) {
	if _, err := NuevoCliente("consul:8500"); err == nil {
		t.Fatal("se aceptó una dirección de Consul sin esquema")
	}
}
