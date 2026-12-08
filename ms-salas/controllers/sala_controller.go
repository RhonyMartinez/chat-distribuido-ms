package controllers

import (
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
	room, created := h.service.Create(request.Name)
	if !created {
		c.JSON(http.StatusConflict, gin.H{"error": "room already exists"})
		return
	}
	c.JSON(http.StatusCreated, room)
}

func (h *RoomController) List(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"rooms": h.service.List()})
}

func (h *RoomController) Join(c *gin.Context) {
	var request dto.JoinRoomRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Username) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username is required"})
		return
	}
	room, found := h.service.Join(c.Param("id"), request.Username)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "room not found"})
		return
	}
	c.JSON(http.StatusOK, room)
}
