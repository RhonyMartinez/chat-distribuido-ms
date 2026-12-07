package services

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const defaultTelegramAPIBaseURL = "https://api.telegram.org"

type TelegramNotifier struct {
	token       string
	chatID      string
	apiBaseURL  string
	client      HTTPDoer
	wait        WaitFunc
	maxAttempts int
	backoff     time.Duration
	timeout     time.Duration
	mu          sync.Mutex
	sent        map[string]struct{}
}

type telegramMessage struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

func NewTelegramNotifierFromEnv(client HTTPDoer) *TelegramNotifier {
	return NewTelegramNotifier(
		os.Getenv("TELEGRAM_BOT_TOKEN"),
		os.Getenv("TELEGRAM_CHAT_ID"),
		envString("TELEGRAM_API_BASE_URL", defaultTelegramAPIBaseURL),
		client,
	)
}

func NewTelegramNotifier(token, chatID, apiBaseURL string, client HTTPDoer) *TelegramNotifier {
	if client == nil {
		client = &http.Client{}
	}
	if apiBaseURL == "" {
		apiBaseURL = defaultTelegramAPIBaseURL
	}
	return &TelegramNotifier{
		token:       token,
		chatID:      chatID,
		apiBaseURL:  strings.TrimRight(apiBaseURL, "/"),
		client:      client,
		wait:        time.Sleep,
		maxAttempts: envPositiveInt("WEBHOOK_MAX_INTENTOS", 4),
		backoff:     envMilliseconds("WEBHOOK_BACKOFF_MS", time.Second, 30*time.Second),
		timeout:     envMilliseconds("WEBHOOK_TIMEOUT_MS", 5*time.Second, time.Duration(1<<63-1)),
		sent:        make(map[string]struct{}),
	}
}

func (n *TelegramNotifier) Enabled() bool {
	return n != nil && n.token != "" && n.chatID != ""
}

func (n *TelegramNotifier) setRetryPolicy(maxAttempts int, backoff, timeout time.Duration, wait WaitFunc) {
	if maxAttempts > 0 {
		n.maxAttempts = maxAttempts
	}
	n.backoff = backoff
	n.timeout = timeout
	if wait != nil {
		n.wait = wait
	}
}

func (n *TelegramNotifier) Send(eventID, sala, usuario, mensaje string) Outcome {
	if !n.Enabled() {
		return OutcomeSuccess
	}
	if n.wasSent(eventID) {
		return OutcomeSuccess
	}

	text := truncateRunes("["+sala+"] "+usuario+": "+mensaje, 4000)
	body, err := json.Marshal(telegramMessage{ChatID: n.chatID, Text: text})
	if err != nil {
		log.Printf("destination=telegram attempt=1/%d eventId=%q result=permanent status=0", n.maxAttempts, eventID)
		return OutcomePermanent
	}
	url := n.apiBaseURL + "/bot" + n.token + "/sendMessage"
	for attempt := 1; attempt <= n.maxAttempts; attempt++ {
		outcome, status := sendJSON(url, body, n.client, n.timeout)
		// Do not log request errors or the URL: both can contain the bot token.
		log.Printf("destination=telegram attempt=%d/%d eventId=%q result=%s status=%d", attempt, n.maxAttempts, eventID, outcome, status)
		if outcome == OutcomeSuccess {
			n.markSent(eventID)
			return OutcomeSuccess
		}
		if outcome == OutcomePermanent || attempt == n.maxAttempts {
			return outcome
		}
		n.wait(retryDelay(n.backoff, attempt))
	}
	return OutcomeRetryable
}

func (n *TelegramNotifier) wasSent(eventID string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	_, exists := n.sent[eventID]
	return exists
}

func (n *TelegramNotifier) markSent(eventID string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent[eventID] = struct{}{}
}

func truncateRunes(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return value
}

func retryDelay(base time.Duration, attempt int) time.Duration {
	delay := base
	for multiplier := 1; multiplier < attempt && delay < 30*time.Second; multiplier++ {
		delay *= 2
	}
	if delay > 30*time.Second {
		return 30 * time.Second
	}
	return delay
}
