package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGeminiModeratorSendsOnlyMessageAndUsesStructuredOutput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/models/gemini-4-neon:generateContent" {
			t.Errorf("request = %s %s, want POST to generateContent", request.Method, request.URL.Path)
		}
		if request.Header.Get("x-goog-api-key") != "synthetic-api-key" {
			t.Errorf("x-goog-api-key = %q, want test key header", request.Header.Get("x-goog-api-key"))
		}
		if request.URL.RawQuery != "" {
			t.Errorf("request query = %q, want no API key in URL", request.URL.RawQuery)
		}
		var payload map[string]interface{}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Errorf("encode decoded request: %v", err)
		}
		requestJSON := string(encoded)
		if !strings.Contains(requestJSON, "texto sintético de prueba") ||
			strings.Contains(requestJSON, "username") || strings.Contains(requestJSON, "general") {
			t.Errorf("request did not contain only synthetic message data: %s", requestJSON)
		}
		if !strings.Contains(requestJSON, "responseJsonSchema") || !strings.Contains(requestJSON, "application/json") {
			t.Errorf("request did not ask for structured JSON output: %s", requestJSON)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(writer, `{"candidates":[{"content":{"parts":[{"text":"{\"allowed\":true}"}]}}]}`)
	}))
	defer server.Close()

	moderator := newGeminiModerator("synthetic-api-key", "gemini-4-neon", server.URL+"/models/", server.Client())
	allowed, err := moderator.Moderate(context.Background(), "texto sintético de prueba")
	if err != nil || !allowed {
		t.Fatalf("Moderate() = %v, %v; want allowed", allowed, err)
	}
}

func TestGeminiModeratorRejectsMalformedDecision(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(writer, `{"candidates":[{"content":{"parts":[{"text":"{}"}]}}]}`)
	}))
	defer server.Close()

	moderator := newGeminiModerator("synthetic-api-key", "test-model", server.URL+"/models/", server.Client())
	if allowed, err := moderator.Moderate(context.Background(), "mensaje sintético"); err == nil || !allowed {
		t.Fatalf("Moderate() = %v, %v; want fail-open result and error", allowed, err)
	}
}

func TestGeminiModeratorReturnsExplicitBlockDecision(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(writer, `{"candidates":[{"content":{"parts":[{"text":"{\"allowed\":false}"}]}}]}`)
	}))
	defer server.Close()

	moderator := newGeminiModerator("synthetic-api-key", "test-model", server.URL+"/models/", server.Client())
	if allowed, err := moderator.Moderate(context.Background(), "amenaza sintética"); err != nil || allowed {
		t.Fatalf("Moderate() = %v, %v; want blocked without error", allowed, err)
	}
}

func TestGeminiModeratorWithoutAPIKeyAllowsWithoutRequest(t *testing.T) {
	moderator := NewGeminiModerator("", "")
	if moderator.Enabled() {
		t.Fatal("moderator unexpectedly enabled without an API key")
	}
	if allowed, err := moderator.Moderate(context.Background(), "mensaje sintético"); err != nil || !allowed {
		t.Fatalf("Moderate() without a key = %v, %v; want fail-open allow", allowed, err)
	}
}
