package controllers

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"unichat/sistema-externo/dto"
	"unichat/sistema-externo/services"
)

type WebhookController struct {
	service *services.WebhookService
}

func NewWebhookController(service *services.WebhookService) *WebhookController {
	return &WebhookController{service: service}
}

func (h *WebhookController) RegisterRoutes(router *gin.Engine) {
	router.POST("/webhook", h.Receive)
	router.GET("/webhook/events", h.List)
}

func (h *WebhookController) Health(c *gin.Context) {
	instance := os.Getenv("INSTANCE_ID")
	if instance == "" {
		instance = "sistema-externo-1"
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "sistema-externo", "instance": instance})
}

func (h *WebhookController) Receive(c *gin.Context) {
	var request dto.WebhookEvent
	if err := c.ShouldBindJSON(&request); err != nil || request.EventID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "eventId is required"})
		return
	}
	created := h.service.Receive(request)
	c.JSON(http.StatusAccepted, dto.WebhookResponse{EventID: request.EventID, Duplicate: !created})
}

func (h *WebhookController) List(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"events": h.service.List()})
}
