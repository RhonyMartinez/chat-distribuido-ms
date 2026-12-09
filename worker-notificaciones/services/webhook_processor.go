package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"unichat/worker-notificaciones/entities"
)

type Outcome uint8

const (
	OutcomeSuccess Outcome = iota
	OutcomeRetryable
	OutcomePermanent
)

func (o Outcome) String() string {
	switch o {
	case OutcomeSuccess:
		return "success"
	case OutcomeRetryable:
		return "retryable"
	case OutcomePermanent:
		return "permanent"
	default:
		return "unknown"
	}
}

type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type WaitFunc func(time.Duration)

type WebhookProcessor struct {
	url         string
	client      HTTPDoer
	wait        WaitFunc
	maxAttempts int
	backoff     time.Duration
	timeout     time.Duration
	telegram    *TelegramNotifier
}

type webhookEvent struct {
	EventID string `json:"eventId"`
	Sala    string `json:"sala"`
	Usuario string `json:"usuario"`
	Mensaje string `json:"mensaje"`
	Fecha   string `json:"fecha"`
}

func NewWebhookProcessorFromEnv(client HTTPDoer, wait WaitFunc) *WebhookProcessor {
	if client == nil {
		client = &http.Client{}
	}
	if wait == nil {
		wait = time.Sleep
	}
	return &WebhookProcessor{
		url:         envString("EXTERNAL_WEBHOOK_URL", "http://sistema-externo:8080/webhook"),
		client:      client,
		wait:        wait,
		maxAttempts: envPositiveInt("WEBHOOK_MAX_INTENTOS", 4),
		backoff:     envMilliseconds("WEBHOOK_BACKOFF_MS", time.Second, 30*time.Second),
		timeout:     envMilliseconds("WEBHOOK_TIMEOUT_MS", 5*time.Second, time.Duration(1<<63-1)),
	}
}

func NewWebhookProcessor(url string, client HTTPDoer, wait WaitFunc, maxAttempts int, backoff, timeout time.Duration) *WebhookProcessor {
	if client == nil {
		client = &http.Client{}
	}
	if wait == nil {
		wait = time.Sleep
	}
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	if backoff < 0 {
		backoff = 0
	}
	if backoff > 30*time.Second {
		backoff = 30 * time.Second
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &WebhookProcessor{
		url:         url,
		client:      client,
		wait:        wait,
		maxAttempts: maxAttempts,
		backoff:     backoff,
		timeout:     timeout,
	}
}

func (p *WebhookProcessor) ProcesarEvento(body []byte) (string, Outcome) {
	var event entities.Event
	if err := json.Unmarshal(body, &event); err != nil {
		log.Printf("destination=webhook attempt=1/%d eventId=%q result=permanent status=0", p.maxAttempts, "")
		return "", OutcomePermanent
	}
	eventID := event.EventID
	if strings.TrimSpace(event.EventID) == "" {
		log.Printf("destination=webhook attempt=1/%d eventId=%q result=permanent status=0", p.maxAttempts, eventID)
		return eventID, OutcomePermanent
	}
	if event.Tipo == "" {
		event.Tipo = entities.EventTypeMessage
	}
	switch event.Tipo {
	case entities.EventTypeEntry, entities.EventTypeExit:
		return eventID, OutcomeSuccess
	case entities.EventTypeMessage:
	default:
		log.Printf("destination=webhook attempt=1/%d eventId=%q result=permanent status=0", p.maxAttempts, eventID)
		return eventID, OutcomePermanent
	}

	payload, err := json.Marshal(webhookEvent{
		EventID: event.EventID,
		Sala:    event.Sala,
		Usuario: event.Usuario,
		Mensaje: event.Mensaje,
		Fecha:   event.Fecha,
	})
	if err != nil {
		log.Printf("destination=webhook attempt=1/%d eventId=%q result=permanent status=0", p.maxAttempts, eventID)
		return eventID, OutcomePermanent
	}

	webhookOutcome := p.sendWithRetry("webhook", eventID, p.url, payload, p.client)
	telegramOutcome := OutcomeSuccess
	if event.Notificar && p.telegram != nil && p.telegram.Enabled() {
		telegramOutcome = p.telegram.Send(eventID, event.Sala, event.Usuario, event.Mensaje)
	}
	return eventID, combineOutcomes(webhookOutcome, telegramOutcome)
}

func (p *WebhookProcessor) WithTelegram(notifier *TelegramNotifier) *WebhookProcessor {
	p.telegram = notifier
	if notifier != nil {
		notifier.setRetryPolicy(p.maxAttempts, p.backoff, p.timeout, p.wait)
	}
	return p
}

func (p *WebhookProcessor) sendWithRetry(destination, eventID, targetURL string, payload []byte, client HTTPDoer) Outcome {
	for attempt := 1; attempt <= p.maxAttempts; attempt++ {
		outcome, status := sendJSON(targetURL, payload, client, p.timeout)
		log.Printf("destination=%s attempt=%d/%d eventId=%q result=%s status=%d", destination, attempt, p.maxAttempts, eventID, outcome, status)
		if outcome != OutcomeRetryable || attempt == p.maxAttempts {
			return outcome
		}
		p.wait(p.retryDelay(attempt))
	}
	return OutcomeRetryable
}

func sendJSON(targetURL string, payload []byte, client HTTPDoer, timeout time.Duration) (Outcome, int) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(payload))
	if err != nil {
		return OutcomePermanent, 0
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return OutcomeRetryable, 0
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return OutcomeSuccess, response.StatusCode
	}
	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
		return OutcomeRetryable, response.StatusCode
	}
	return OutcomePermanent, response.StatusCode
}

func combineOutcomes(outcomes ...Outcome) Outcome {
	result := OutcomeSuccess
	for _, outcome := range outcomes {
		if outcome == OutcomePermanent {
			return OutcomePermanent
		}
		if outcome == OutcomeRetryable {
			result = OutcomeRetryable
		}
	}
	return result
}

func (p *WebhookProcessor) retryDelay(attempt int) time.Duration {
	delay := p.backoff
	for multiplier := 1; multiplier < attempt && delay < 30*time.Second; multiplier++ {
		delay *= 2
	}
	if delay > 30*time.Second {
		return 30 * time.Second
	}
	return delay
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envPositiveInt(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

func envMilliseconds(key string, fallback, maximum time.Duration) time.Duration {
	value, err := strconv.ParseInt(os.Getenv(key), 10, 64)
	if err != nil || value < 1 {
		return fallback
	}
	maximumMilliseconds := int64(maximum / time.Millisecond)
	if value > maximumMilliseconds {
		return maximum
	}
	return time.Duration(value) * time.Millisecond
}
