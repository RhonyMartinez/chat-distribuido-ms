package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"unichat/sistema-externo/entities"
)

func TestDiscordNotifierSendsEventWithoutMentionParsing(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/webhooks/test-token" {
			t.Errorf("path = %s, want Discord webhook path", r.URL.Path)
		}
		if contentType := r.Header.Get("Content-Type"); contentType != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", contentType)
		}

		var payload discordWebhookPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, expected := range []string{"general", "ana", "hola", "evt-discord", "2026-12-08T15:04:05Z"} {
			if !strings.Contains(payload.Content, expected) {
				t.Errorf("content %q does not include %q", payload.Content, expected)
			}
		}
		if payload.AllowedMentions.Parse == nil || len(payload.AllowedMentions.Parse) != 0 {
			t.Errorf("allowed_mentions.parse = %v, want an empty array", payload.AllowedMentions.Parse)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	notifier, err := NewDiscordNotifier(server.URL+"/api/webhooks/test-token", server.Client())
	if err != nil {
		t.Fatalf("create notifier: %v", err)
	}
	err = notifier.Send(context.Background(), entities.Event{
		EventID: "evt-discord",
		Sala:    "general",
		Usuario: "ana",
		Mensaje: "hola",
		Fecha:   "2026-12-08T15:04:05Z",
	})
	if err != nil {
		t.Fatalf("send event: %v", err)
	}
}

func TestDiscordNotifierReportsHTTPStatusWithoutWebhookURL(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	webhookURL := server.URL + "/api/webhooks/private-token"
	notifier, err := NewDiscordNotifier(webhookURL, server.Client())
	if err != nil {
		t.Fatalf("create notifier: %v", err)
	}
	err = notifier.Send(context.Background(), entities.Event{EventID: "evt-429"})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("send error = %v, want HTTP 429", err)
	}
	if strings.Contains(err.Error(), "private-token") {
		t.Fatal("send error exposed the webhook URL")
	}
}

func TestDiscordNotifierRejectsNonHTTPSOrNonWebhookURL(t *testing.T) {
	for _, webhookURL := range []string{
		"http://discord.com/api/webhooks/id/token",
		"https://discord.com/not-a-webhook",
	} {
		if _, err := NewDiscordNotifier(webhookURL, nil); err == nil {
			t.Errorf("NewDiscordNotifier(%q) succeeded, want validation error", webhookURL)
		}
	}
}

func TestFormatDiscordContentIsLimitedToDiscordMaximum(t *testing.T) {
	content := formatDiscordContent(entities.Event{Mensaje: strings.Repeat("😀", 2000)})
	units := 0
	for _, character := range content {
		if character > 0xFFFF {
			units += 2
		} else {
			units++
		}
	}
	if units > discordContentLimit {
		t.Fatalf("Discord content length = %d UTF-16 units, want <= %d", units, discordContentLimit)
	}
}
