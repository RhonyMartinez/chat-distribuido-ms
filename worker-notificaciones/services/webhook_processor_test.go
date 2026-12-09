package services

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const validEventBody = `{"eventId":"evt-1","sala":"general","usuario":"ana","mensaje":"hola","fecha":"2026-12-08T15:04:05Z","notificar":true}`

func newTestProcessor(url string, client HTTPDoer, waits *[]time.Duration, maxAttempts int) *WebhookProcessor {
	wait := func(duration time.Duration) {
		if waits != nil {
			*waits = append(*waits, duration)
		}
	}
	return NewWebhookProcessor(url, client, wait, maxAttempts, 10*time.Millisecond, time.Second)
}

func TestWebhookSuccessOnFirstAttempt(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request: method=%s content-type=%s", r.Method, r.Header.Get("Content-Type"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		if _, includesNotificar := payload["notificar"]; includesNotificar {
			t.Error("webhook payload should omit notificar")
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	var waits []time.Duration
	processor := newTestProcessor(server.URL, server.Client(), &waits, 4)
	_, outcome := processor.ProcesarEvento([]byte(validEventBody))
	if outcome != OutcomeSuccess || calls.Load() != 1 || len(waits) != 0 {
		t.Fatalf("outcome/calls/waits = %s/%d/%d, want success/1/0", outcome, calls.Load(), len(waits))
	}
}

func TestWebhookRetries503ThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"eventId":"evt-1","duplicate":true}`)
	}))
	defer server.Close()

	var waits []time.Duration
	processor := newTestProcessor(server.URL, server.Client(), &waits, 4)
	_, outcome := processor.ProcesarEvento([]byte(validEventBody))
	if outcome != OutcomeSuccess || calls.Load() != 3 {
		t.Fatalf("outcome/calls = %s/%d, want success/3", outcome, calls.Load())
	}
	if len(waits) != 2 || waits[0] != 10*time.Millisecond || waits[1] != 20*time.Millisecond {
		t.Fatalf("waits = %v, want [10ms 20ms]", waits)
	}
}

func TestWebhookExhaustsExactlyConfiguredAttempts(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	var waits []time.Duration
	processor := newTestProcessor(server.URL, server.Client(), &waits, 4)
	_, outcome := processor.ProcesarEvento([]byte(validEventBody))
	if outcome != OutcomeRetryable || calls.Load() != 4 || len(waits) != 3 {
		t.Fatalf("outcome/calls/waits = %s/%d/%d, want retryable/4/3", outcome, calls.Load(), len(waits))
	}
}

func TestWebhook400IsPermanentWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	var waits []time.Duration
	processor := newTestProcessor(server.URL, server.Client(), &waits, 4)
	_, outcome := processor.ProcesarEvento([]byte(validEventBody))
	if outcome != OutcomePermanent || calls.Load() != 1 || len(waits) != 0 {
		t.Fatalf("outcome/calls/waits = %s/%d/%d, want permanent/1/0", outcome, calls.Load(), len(waits))
	}
}

func TestInvalidEventsArePermanentWithoutWebhookCall(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))
	defer server.Close()

	processor := newTestProcessor(server.URL, server.Client(), nil, 4)
	for _, body := range []string{`{"eventId":`, `{"sala":"general"}`} {
		_, outcome := processor.ProcesarEvento([]byte(body))
		if outcome != OutcomePermanent {
			t.Errorf("body %q outcome = %s, want permanent", body, outcome)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("webhook calls = %d, want 0", calls.Load())
	}
}

func TestRoomActivityEventsDoNotSendExternalOrTelegramNotifications(t *testing.T) {
	var webhookCalls atomic.Int32
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		webhookCalls.Add(1)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer webhook.Close()

	var telegramCalls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		telegramCalls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer telegram.Close()

	processor := newTestProcessor(webhook.URL, webhook.Client(), nil, 4)
	processor.WithTelegram(NewTelegramNotifier("token", "chat", telegram.URL, telegram.Client()))
	for _, eventType := range []string{"entrada", "salida"} {
		body := `{"eventId":"evt-` + eventType + `","tipo":"` + eventType + `","sala":"general","usuario":"ana","notificar":true}`
		if _, outcome := processor.ProcesarEvento([]byte(body)); outcome != OutcomeSuccess {
			t.Errorf("activity type %q outcome = %s, want success", eventType, outcome)
		}
	}
	if webhookCalls.Load() != 0 || telegramCalls.Load() != 0 {
		t.Fatalf("webhook/Telegram calls = %d/%d, want 0/0", webhookCalls.Load(), telegramCalls.Load())
	}
}

func TestDuplicate202IsSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"eventId":"evt-1","duplicate":true}`)
	}))
	defer server.Close()

	processor := newTestProcessor(server.URL, server.Client(), nil, 4)
	_, outcome := processor.ProcesarEvento([]byte(validEventBody))
	if outcome != OutcomeSuccess {
		t.Fatalf("outcome = %s, want success", outcome)
	}
}

func TestClosedServerIsRetryable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := server.URL
	server.Close()

	var waits []time.Duration
	processor := newTestProcessor(url, http.DefaultClient, &waits, 2)
	_, outcome := processor.ProcesarEvento([]byte(validEventBody))
	if outcome != OutcomeRetryable || len(waits) != 1 {
		t.Fatalf("outcome/waits = %s/%d, want retryable/1", outcome, len(waits))
	}
}

func TestBackoffCapsAtThirtySeconds(t *testing.T) {
	processor := NewWebhookProcessor("", nil, nil, 8, 20*time.Second, time.Second)
	delays := []time.Duration{processor.retryDelay(1), processor.retryDelay(2), processor.retryDelay(3)}
	want := []time.Duration{20 * time.Second, 30 * time.Second, 30 * time.Second}
	for i := range want {
		if delays[i] != want[i] {
			t.Errorf("delay[%d] = %s, want %s", i, delays[i], want[i])
		}
	}
}

func TestWebhookBodyDoesNotContainNotificationFlag(t *testing.T) {
	var payload string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		payload = string(body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	processor := newTestProcessor(server.URL, server.Client(), nil, 1)
	_, _ = processor.ProcesarEvento([]byte(validEventBody))
	if strings.Contains(payload, "notificar") {
		t.Fatalf("payload contains notificar: %s", payload)
	}
}
