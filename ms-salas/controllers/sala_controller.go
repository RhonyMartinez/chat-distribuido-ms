package controllers

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"unichat/ms-salas/dto"
	"unichat/ms-salas/services"
)

type RoomController struct {
	service *services.RoomService
}

func NewRoomController(service *services.RoomService) *RoomController {
	return &RoomController{service: service}
}

func (h *RoomController) RegisterRoutes(router *gin.Engine, idempotencyMiddleware gin.HandlerFunc) {
	router.POST("/api/salas", idempotencyMiddleware, h.Create)
	router.GET("/api/salas", h.List)
	router.GET("/api/salas/:id", h.Get)
	router.PATCH("/api/salas/:id/notificaciones", h.UpdateNotifications)
	router.POST("/api/salas/:id/unirse", idempotencyMiddleware, h.Join)
}

func (h *RoomController) Health(c *gin.Context) {
	instance := os.Getenv("INSTANCE_ID")
	if instance == "" {
		instance = "ms-salas-1"
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "ms-salas", "instance": instance})
}

func (h *RoomController) Create(c *gin.Context) {
	var request dto.CreateRoomRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	room, created, err := h.service.CreateWithNotifications(c.Request.Context(), request.Name, request.NotificationsActive)
	if err != nil {
		log.Printf("create room failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "room storage unavailable"})
		return
	}
	if !created {
		c.JSON(http.StatusConflict, gin.H{"error": "room already exists"})
		return
	}
	c.JSON(http.StatusCreated, room)
}

func (h *RoomController) List(c *gin.Context) {
	rooms, err := h.service.List(c.Request.Context())
	if err != nil {
		log.Printf("list rooms failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "room storage unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"rooms": rooms})
}

func (h *RoomController) Get(c *gin.Context) {
	room, found, err := h.service.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		log.Printf("get room failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "room storage unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
		return
	}
	c.JSON(http.StatusOK, room)
}

func (h *RoomController) UpdateNotifications(c *gin.Context) {
	var request dto.UpdateNotificationsRequest
	if err := c.ShouldBindJSON(&request); err != nil || request.NotificationsActive == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "notificationsActive is required"})
		return
	}
	room, found, err := h.service.SetNotificationsActive(c.Request.Context(), c.Param("id"), *request.NotificationsActive)
	if err != nil {
		log.Printf("update room notifications failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "room storage unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
		return
	}
	c.JSON(http.StatusOK, room)
}

func (h *RoomController) Join(c *gin.Context) {
	var request dto.JoinRoomRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Username) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username is required"})
		return
	}
	room, found, err := h.service.Join(c.Request.Context(), c.Param("id"), request.Username)
	if err != nil {
		log.Printf("join room failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "room storage unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
		return
	}
	c.JSON(http.StatusOK, room)
}
