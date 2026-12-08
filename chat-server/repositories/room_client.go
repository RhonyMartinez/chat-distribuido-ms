package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"unichat/chat-server/entities"
)

var ErrRoomNotFound = errors.New("room not found")

type RoomClient struct {
	baseURL string
	http    *http.Client
}

func NewRoomClient(baseURL string) (*RoomClient, error) {
	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid room service URL %q", baseURL)
	}
	return &RoomClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 3 * time.Second},
	}, nil
}

func (c *RoomClient) Get(ctx context.Context, roomID string) (entities.Room, error) {
	endpoint := c.baseURL + "/api/salas/" + url.PathEscape(roomID)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return entities.Room{}, fmt.Errorf("create room lookup request: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return entities.Room{}, fmt.Errorf("request room %q: %w", roomID, err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return entities.Room{}, ErrRoomNotFound
	}
	if response.StatusCode != http.StatusOK {
		return entities.Room{}, fmt.Errorf("room service returned HTTP %d for room %q", response.StatusCode, roomID)
	}
	var room entities.Room
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&room); err != nil {
		return entities.Room{}, fmt.Errorf("decode room %q: %w", roomID, err)
	}
	return room, nil
}
