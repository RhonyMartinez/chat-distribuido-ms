package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"unichat/chat-server/entities"
	"unichat/chat-server/services"
)

type ChatController struct {
	service  *services.ChatService
	hub      *services.RedisHub
	instance string
	upgrader websocket.Upgrader
}

type incomingFrame struct {
	Type            string `json:"type"`
	Message         string `json:"message"`
	ClientMessageID string `json:"clientMessageId"`
}

type outgoingFrame struct {
	Type    string `json:"type"`
	Message string `json:"message,omitempty"`
	EventID string `json:"eventId,omitempty"`
}

func NewChatController(service *services.ChatService, hub *services.RedisHub, instanceID string) *ChatController {
	return &ChatController{
		service:  service,
		hub:      hub,
		instance: instanceID,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin: func(request *http.Request) bool {
				origin := request.Header.Get("Origin")
				if origin == "" {
					return true
				}
				parsed, err := url.Parse(origin)
				return err == nil && strings.EqualFold(parsed.Host, request.Host)
			},
		},
	}
}

func (h *ChatController) RegisterRoutes(router *gin.Engine) {
	router.GET("/ws", h.Connect)
}

func (h *ChatController) Connect(c *gin.Context) {
	username := strings.TrimSpace(c.Query("usuario"))
	roomID := strings.TrimSpace(c.Query("sala"))
	ctx := c.Request.Context()
	room, err := h.service.Room(ctx, roomID, username)
	if errors.Is(err, services.ErrRoomNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
		return
	}
	if errors.Is(err, services.ErrNotRoomMember) {
		c.JSON(http.StatusForbidden, gin.H{"error": "join the room before connecting"})
		return
	}
	if err != nil {
		if errors.Is(err, services.ErrInvalidMessage) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "sala and usuario are required"})
			return
		}
		log.Printf("instance=%s room lookup failed: %v", h.instance, err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "room service unavailable"})
		return
	}

	subscription := h.hub.Subscribe(ctx, roomID)
	if _, err := subscription.Receive(ctx); err != nil {
		subscription.Close()
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "chat broker unavailable"})
		return
	}
	connection, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		subscription.Close()
		return
	}

	connectionContext, cancel := context.WithCancel(ctx)
	if err := h.hub.MarkOnline(connectionContext, username, h.instance); err != nil {
		cancel()
		subscription.Close()
		if writeErr := connection.WriteJSON(outgoingFrame{Type: "error", Message: "presence service unavailable"}); writeErr != nil {
			log.Printf("instance=%s could not report presence failure: %v", h.instance, writeErr)
		}
		connection.Close()
		return
	}
	log.Printf("instance=%s websocket connected username=%q room=%q", h.instance, username, roomID)

	outbound := make(chan []byte, 32)
	writerDone := make(chan struct{})
	go h.writePump(connectionContext, connection, subscription, outbound, roomID, room.Members, writerDone)
	defer func() {
		cancel()
		subscription.Close()
		connection.Close()
		<-writerDone
		log.Printf("instance=%s websocket disconnected username=%q room=%q", h.instance, username, roomID)

		cleanupContext, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if err := h.hub.MarkOffline(cleanupContext, username); err != nil {
			log.Printf("instance=%s presence cleanup failed: %v", h.instance, err)
		}
		if err := h.broadcastPresence(cleanupContext, roomID, room.Members); err != nil {
			log.Printf("instance=%s presence broadcast failed: %v", h.instance, err)
		}
		if err := h.service.RecordRoomActivity(cleanupContext, roomID, username, entities.EventTypeExit); err != nil {
			log.Printf("instance=%s room exit history failed: %v", h.instance, err)
		}
	}()

	activityContext, activityCancel := context.WithTimeout(connectionContext, 5*time.Second)
	if err := h.service.RecordRoomActivity(activityContext, roomID, username, entities.EventTypeEntry); err != nil {
		log.Printf("instance=%s room entry history failed: %v", h.instance, err)
	}
	activityCancel()

	if err := h.broadcastPresence(connectionContext, roomID, room.Members); err != nil {
		log.Printf("instance=%s presence broadcast failed: %v", h.instance, err)
	}
	connection.SetReadLimit(8 << 10)
	if err := connection.SetReadDeadline(time.Now().Add(45 * time.Second)); err != nil {
		log.Printf("instance=%s could not set WebSocket read deadline: %v", h.instance, err)
		return
	}
	connection.SetPongHandler(func(string) error {
		return connection.SetReadDeadline(time.Now().Add(45 * time.Second))
	})
	var lastTyping time.Time
	for {
		messageType, payload, readErr := connection.ReadMessage()
		if readErr != nil {
			break
		}
		if messageType != websocket.TextMessage {
			h.enqueueError(outbound, writerDone, "only text frames are supported", "")
			continue
		}
		var incoming incomingFrame
		if err := json.Unmarshal(payload, &incoming); err != nil {
			h.enqueueError(outbound, writerDone, "invalid JSON frame", "")
			continue
		}
		switch incoming.Type {
		case "heartbeat":
			if err := h.hub.MarkOnline(connectionContext, username, h.instance); err != nil {
				h.enqueueError(outbound, writerDone, "presence update failed", "")
			}
		case "typing":
			if !lastTyping.IsZero() && time.Since(lastTyping) < time.Second {
				continue
			}
			lastTyping = time.Now()
			if err := h.hub.PublishTyping(connectionContext, roomID, username); err != nil {
				h.enqueueError(outbound, writerDone, "typing update failed", "")
			}
		case "message":
			event, err := h.service.SendMessage(connectionContext, roomID, username, incoming.ClientMessageID, incoming.Message)
			if err != nil {
				if event.EventID != "" {
					log.Printf("instance=%s eventId=%s post-publish processing failed: %v", h.instance, event.EventID, err)
					h.enqueueError(outbound, writerDone, "message was accepted but delivery confirmation failed; retry with the same clientMessageId", event.EventID)
					continue
				}
				if errors.Is(err, services.ErrMessageBlocked) {
					h.enqueueError(outbound, writerDone, "message blocked by content moderation", "")
				} else if errors.Is(err, services.ErrInvalidMessage) || errors.Is(err, services.ErrIdempotencyConflict) {
					h.enqueueError(outbound, writerDone, err.Error(), "")
				} else {
					log.Printf("instance=%s could not accept chat message: %v", h.instance, err)
					h.enqueueError(outbound, writerDone, "message could not be accepted", "")
				}
			}
		default:
			h.enqueueError(outbound, writerDone, "unsupported frame type", "")
		}
	}
}

func (h *ChatController) writePump(ctx context.Context, connection *websocket.Conn, subscription *redis.PubSub, outbound <-chan []byte, roomID string, members []string, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	presenceTicker := time.NewTicker(time.Second)
	defer presenceTicker.Stop()
	messages := subscription.Channel()
	for {
		select {
		case message, open := <-messages:
			if !open {
				_ = connection.Close()
				return
			}
			var event struct {
				Type      string `json:"type"`
				EventID   string `json:"eventId"`
				Instancia string `json:"instancia"`
			}
			if json.Unmarshal([]byte(message.Payload), &event) == nil && event.Type == "message" {
				log.Printf("instance=%s redis_pubsub received room=%q eventId=%q source_instance=%q", h.instance, roomID, event.EventID, event.Instancia)
			}
			if err := writeWebSocketMessage(connection, []byte(message.Payload)); err != nil {
				_ = connection.Close()
				return
			}
		case payload := <-outbound:
			if err := writeWebSocketMessage(connection, payload); err != nil {
				_ = connection.Close()
				return
			}
		case <-ticker.C:
			_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := connection.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
				_ = connection.Close()
				return
			}
		case <-presenceTicker.C:
			if err := h.broadcastPresence(ctx, roomID, members); err != nil {
				log.Printf("instance=%s presence refresh failed room=%q: %v", h.instance, roomID, err)
			}
		case <-ctx.Done():
			_ = connection.Close()
			return
		}
	}
}

func writeWebSocketMessage(connection *websocket.Conn, payload []byte) error {
	_ = connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return connection.WriteMessage(websocket.TextMessage, payload)
}

func (h *ChatController) enqueueError(outbound chan<- []byte, writerDone <-chan struct{}, message, eventID string) {
	payload, err := json.Marshal(outgoingFrame{Type: "error", Message: message, EventID: eventID})
	if err != nil {
		log.Printf("instance=%s could not encode WebSocket error", h.instance)
		return
	}
	select {
	case outbound <- payload:
	case <-writerDone:
	}
}

func (h *ChatController) broadcastPresence(ctx context.Context, roomID string, members []string) error {
	return h.hub.PublishPresenceIfChanged(ctx, roomID, members)
}

func (h *ChatController) Health(c *gin.Context) {
	c.Header("X-Instance", h.instance)
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "chat-server", "instance": h.instance})
}
