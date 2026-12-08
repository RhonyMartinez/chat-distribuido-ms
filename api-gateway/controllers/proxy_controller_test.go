package controllers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func proxyTestRouter(targets ...*url.URL) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Any("/*path", NewProxyController(targets).Handler())
	return router
}

func proxyTestTarget(t *testing.T, server *httptest.Server) *url.URL {
	t.Helper()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse upstream URL: %v", err)
	}
	return target
}

func proxyTestRequest(t *testing.T, server *httptest.Server, method, path string, body io.Reader) (int, string) {
	t.Helper()
	request, err := http.NewRequest(method, server.URL+path, body)
	if err != nil {
		t.Fatalf("create gateway request: %v", err)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatalf("send gateway request: %v", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read gateway response: %v", err)
	}
	return response.StatusCode, string(responseBody)
}

func TestProxyControllerBalancesTargetsRoundRobin(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "first")
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "second")
	}))
	defer second.Close()

	router := proxyTestRouter(proxyTestTarget(t, first), proxyTestTarget(t, second))
	gateway := httptest.NewServer(router)
	defer gateway.Close()

	wantBodies := []string{"first", "second", "first", "second"}
	for i, wantBody := range wantBodies {
		status, body := proxyTestRequest(t, gateway, http.MethodGet, "/api/usuarios/ana", nil)
		if status != http.StatusOK || body != wantBody {
			t.Errorf("request %d = status %d, body %q; want status %d, body %q",
				i+1, status, body, http.StatusOK, wantBody)
		}
	}
}

func TestProxyControllerPreservesMethodPathQueryAndBody(t *testing.T) {
	type observedRequest struct {
		method string
		path   string
		query  string
		body   string
	}
	observed := make(chan observedRequest, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var received observedRequest
		received.method = r.Method
		received.path = r.URL.Path
		received.query = r.URL.RawQuery
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read upstream request body: %v", err)
		}
		received.body = string(body)
		observed <- received
		w.WriteHeader(http.StatusAccepted)
	}))
	defer upstream.Close()

	router := proxyTestRouter(proxyTestTarget(t, upstream))
	gateway := httptest.NewServer(router)
	defer gateway.Close()
	status, _ := proxyTestRequest(t, gateway, http.MethodPost, "/api/salas/estudio?pagina=2&limite=5", strings.NewReader("payload"))

	if status != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", status, http.StatusAccepted)
	}
	received := <-observed
	if received.method != http.MethodPost || received.path != "/api/salas/estudio" || received.query != "pagina=2&limite=5" || received.body != "payload" {
		t.Errorf("upstream request = %s %s?%s body %q; want POST /api/salas/estudio?pagina=2&limite=5 body %q",
			received.method, received.path, received.query, received.body, "payload")
	}
}

func TestProxyControllerReturnsBadGatewayWhenUpstreamIsUnavailable(t *testing.T) {
	upstream := httptest.NewServer(http.NotFoundHandler())
	target := proxyTestTarget(t, upstream)
	upstream.Close()

	gateway := httptest.NewServer(proxyTestRouter(target))
	defer gateway.Close()
	status, body := proxyTestRequest(t, gateway, http.MethodGet, "/api/usuarios/ana", nil)
	if status != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", status, http.StatusBadGateway)
	}
	if !strings.Contains(body, "upstream unavailable") {
		t.Errorf("response body = %q, want upstream unavailable error", body)
	}
}
