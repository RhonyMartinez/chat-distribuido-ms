package services

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"unichat/worker-notificaciones/entities"
)

const fakeTelegramToken = "123456:TEST-TOKEN"

func telegramEventBody(t *testing.T, event entities.Event) []byte {
	t.Helper()
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("encode event: %v", err)
	}
	return body
}

func newProcessorWithTelegram(webhook *httptest.Server, telegramURL, token, chatID string, telegramClient HTTPDoer, waits *[]time.Duration, maxAttempts int) *WebhookProcessor {
	processor := newTestProcessor(webhook.URL, webhook.Client(), waits, maxAttempts)
	notifier := NewTelegramNotifier(token, chatID, telegramURL, telegramClient)
	return processor.WithTelegram(notifier)
}

func newSuccessfulWebhook(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls != nil {
			calls.Add(1)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
}

func TestTelegramEnabledSendsExpectedRequest(t *testing.T) {
	var webhookCalls atomic.Int32
	webhook := newSuccessfulWebhook(t, &webhookCalls)
	defer webhook.Close()

	var telegramCalls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		telegramCalls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/bot"+fakeTelegramToken+"/sendMessage" {
			t.Errorf("request method/path = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", r.Header.Get("Content-Type"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read Telegram body: %v", err)
		}
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Errorf("decode Telegram body: %v", err)
		}
		if payload["chat_id"] != "-100123" || payload["text"] != "[general] ana: hola" {
			t.Errorf("Telegram payload = %#v", payload)
		}
		if _, exists := payload["parse_mode"]; exists {
			t.Error("Telegram payload must not set parse_mode")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer telegram.Close()

	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "-100123", telegram.Client(), nil, 4)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{
		EventID: "evt-telegram-1", Sala: "general", Usuario: "ana", Mensaje: "hola", Notificar: true,
	}))
	if outcome != OutcomeSuccess || webhookCalls.Load() != 1 || telegramCalls.Load() != 1 {
		t.Fatalf("outcome/webhook/telegram = %s/%d/%d, want success/1/1", outcome, webhookCalls.Load(), telegramCalls.Load())
	}
}

func TestTelegramNotCalledWhenNotificarIsFalse(t *testing.T) {
	var webhookCalls atomic.Int32
	webhook := newSuccessfulWebhook(t, &webhookCalls)
	defer webhook.Close()
	var telegramCalls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		telegramCalls.Add(1)
	}))
	defer telegram.Close()

	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "1", telegram.Client(), nil, 4)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{EventID: "evt-no-telegram", Notificar: false}))
	if outcome != OutcomeSuccess || webhookCalls.Load() != 1 || telegramCalls.Load() != 0 {
		t.Fatalf("outcome/webhook/telegram = %s/%d/%d, want success/1/0", outcome, webhookCalls.Load(), telegramCalls.Load())
	}
}

func TestTelegramDisabledDoesNotCallAPIAndIsSuccess(t *testing.T) {
	var webhookCalls atomic.Int32
	webhook := newSuccessfulWebhook(t, &webhookCalls)
	defer webhook.Close()
	var telegramCalls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		telegramCalls.Add(1)
	}))
	defer telegram.Close()

	processor := newProcessorWithTelegram(webhook, telegram.URL, "", "1", telegram.Client(), nil, 4)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{EventID: "evt-disabled", Notificar: true}))
	if outcome != OutcomeSuccess || webhookCalls.Load() != 1 || telegramCalls.Load() != 0 {
		t.Fatalf("outcome/webhook/telegram = %s/%d/%d, want success/1/0", outcome, webhookCalls.Load(), telegramCalls.Load())
	}
}

func TestTelegramRetries429ThenSucceeds(t *testing.T) {
	webhook := newSuccessfulWebhook(t, nil)
	defer webhook.Close()
	var calls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer telegram.Close()
	var waits []time.Duration
	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "1", telegram.Client(), &waits, 4)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{EventID: "evt-retry-429", Notificar: true}))
	if outcome != OutcomeSuccess || calls.Load() != 2 || len(waits) != 1 || waits[0] != 10*time.Millisecond {
		t.Fatalf("outcome/calls/waits = %s/%d/%v, want success/2/[10ms]", outcome, calls.Load(), waits)
	}
}

func TestTelegram401IsPermanentAfterOneAttempt(t *testing.T) {
	webhook := newSuccessfulWebhook(t, nil)
	defer webhook.Close()
	var calls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer telegram.Close()
	var waits []time.Duration
	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "1", telegram.Client(), &waits, 4)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{EventID: "evt-401", Notificar: true}))
	if outcome != OutcomePermanent || calls.Load() != 1 || len(waits) != 0 {
		t.Fatalf("outcome/calls/waits = %s/%d/%d, want permanent/1/0", outcome, calls.Load(), len(waits))
	}
}

func TestTelegram503ExhaustsConfiguredAttempts(t *testing.T) {
	webhook := newSuccessfulWebhook(t, nil)
	defer webhook.Close()
	var calls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer telegram.Close()
	var waits []time.Duration
	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "1", telegram.Client(), &waits, 3)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{EventID: "evt-503", Notificar: true}))
	if outcome != OutcomeRetryable || calls.Load() != 3 || len(waits) != 2 {
		t.Fatalf("outcome/calls/waits = %s/%d/%d, want retryable/3/2", outcome, calls.Load(), len(waits))
	}
}

func TestTelegramMessageIsTruncatedTo4000Runes(t *testing.T) {
	webhook := newSuccessfulWebhook(t, nil)
	defer webhook.Close()
	var telegramText string
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload telegramMessage
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode Telegram body: %v", err)
		}
		telegramText = payload.Text
		w.WriteHeader(http.StatusOK)
	}))
	defer telegram.Close()
	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "1", telegram.Client(), nil, 1)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{
		EventID: "evt-long", Sala: "general", Usuario: "ana", Mensaje: strings.Repeat("界", 4100), Notificar: true,
	}))
	if outcome != OutcomeSuccess || len([]rune(telegramText)) != 4000 {
		t.Fatalf("outcome/runes = %s/%d, want success/4000", outcome, len([]rune(telegramText)))
	}
}

func TestWebhookSuccessAndTelegramPermanentReturnsPermanent(t *testing.T) {
	var webhookCalls atomic.Int32
	webhook := newSuccessfulWebhook(t, &webhookCalls)
	defer webhook.Close()
	var telegramCalls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		telegramCalls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer telegram.Close()
	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "1", telegram.Client(), nil, 4)
	_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{EventID: "evt-mixed", Notificar: true}))
	if outcome != OutcomePermanent || webhookCalls.Load() != 1 || telegramCalls.Load() != 1 {
		t.Fatalf("outcome/webhook/telegram = %s/%d/%d, want permanent/1/1", outcome, webhookCalls.Load(), telegramCalls.Load())
	}
}

func TestTelegramSuccessIsDeduplicatedAcrossDeliveries(t *testing.T) {
	webhook := newSuccessfulWebhook(t, nil)
	defer webhook.Close()
	var telegramCalls atomic.Int32
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		telegramCalls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer telegram.Close()
	processor := newProcessorWithTelegram(webhook, telegram.URL, fakeTelegramToken, "1", telegram.Client(), nil, 4)
	body := telegramEventBody(t, entities.Event{EventID: "evt-deduplicated", Notificar: true})
	for i := 0; i < 2; i++ {
		if _, outcome := processor.ProcesarEvento(body); outcome != OutcomeSuccess {
			t.Fatalf("delivery %d outcome = %s, want success", i+1, outcome)
		}
	}
	if telegramCalls.Load() != 1 {
		t.Fatalf("Telegram calls = %d, want 1", telegramCalls.Load())
	}
}

func TestTelegramTokenNeverAppearsInLogs(t *testing.T) {
	cases := []struct {
		name   string
		status int
		close  bool
		want   Outcome
	}{
		{name: "success", status: http.StatusOK, want: OutcomeSuccess},
		{name: "server error", status: http.StatusInternalServerError, want: OutcomeRetryable},
		{name: "network error", close: true, want: OutcomeRetryable},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			webhook := newSuccessfulWebhook(t, nil)
			defer webhook.Close()
			telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(testCase.status)
			}))
			url := telegram.URL
			client := telegram.Client()
			if testCase.close {
				telegram.Close()
				client = http.DefaultClient
			} else {
				defer telegram.Close()
			}

			var output bytes.Buffer
			previousOutput := log.Writer()
			previousFlags := log.Flags()
			log.SetOutput(&output)
			log.SetFlags(0)
			t.Cleanup(func() {
				log.SetOutput(previousOutput)
				log.SetFlags(previousFlags)
			})

			processor := newProcessorWithTelegram(webhook, url, fakeTelegramToken, "1", client, nil, 1)
			_, outcome := processor.ProcesarEvento(telegramEventBody(t, entities.Event{EventID: "evt-secret-log", Notificar: true}))
			if outcome != testCase.want {
				t.Fatalf("outcome = %s, want %s", outcome, testCase.want)
			}
			if strings.Contains(output.String(), fakeTelegramToken) {
				t.Fatalf("log contains Telegram token: %s", output.String())
			}
		})
	}
}
