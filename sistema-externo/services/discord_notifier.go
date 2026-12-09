package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"unichat/sistema-externo/entities"
)

const discordContentLimit = 2000

type EventNotifier interface {
	Send(context.Context, entities.Event) error
}

type httpDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type DiscordNotifier struct {
	webhookURL string
	client     httpDoer
}

type discordWebhookPayload struct {
	Content         string                 `json:"content"`
	AllowedMentions discordAllowedMentions `json:"allowed_mentions"`
}

type discordAllowedMentions struct {
	Parse []string `json:"parse"`
}

func NewDiscordNotifierFromEnv() (*DiscordNotifier, error) {
	webhookURL := strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL"))
	if webhookURL == "" {
		return nil, nil
	}

	return NewDiscordNotifier(webhookURL, nil)
}

func NewDiscordNotifier(webhookURL string, client httpDoer) (*DiscordNotifier, error) {
	parsedURL, err := url.Parse(webhookURL)
	if err != nil || parsedURL.Scheme != "https" || parsedURL.Host == "" || !strings.HasPrefix(parsedURL.Path, "/api/webhooks/") {
		return nil, errors.New("DISCORD_WEBHOOK_URL must be an HTTPS Discord webhook URL")
	}
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}

	return &DiscordNotifier{webhookURL: webhookURL, client: client}, nil
}

func (n *DiscordNotifier) Send(ctx context.Context, event entities.Event) error {
	payload, err := json.Marshal(discordWebhookPayload{
		Content: formatDiscordContent(event),
		AllowedMentions: discordAllowedMentions{
			Parse: []string{},
		},
	})
	if err != nil {
		return errors.New("could not encode Discord message")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, n.webhookURL, bytes.NewReader(payload))
	if err != nil {
		return errors.New("could not create Discord request")
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := n.client.Do(request)
	if err != nil {
		return errors.New("Discord webhook request failed")
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Discord webhook returned HTTP %d", response.StatusCode)
	}
	return nil
}

func formatDiscordContent(event entities.Event) string {
	content := fmt.Sprintf(
		"**Nuevo mensaje de UniChat**\nSala: %s\nUsuario: %s\nMensaje: %s\nEvent ID: %s\nFecha: %s",
		event.Sala,
		event.Usuario,
		event.Mensaje,
		event.EventID,
		event.Fecha,
	)
	return truncateDiscordContent(content, discordContentLimit)
}

func truncateDiscordContent(content string, limit int) string {
	var result strings.Builder
	units := 0
	for _, character := range content {
		characterUnits := 1
		if character > 0xFFFF {
			characterUnits = 2
		}
		if units+characterUnits > limit {
			break
		}
		result.WriteRune(character)
		units += characterUnits
	}
	return result.String()
}
