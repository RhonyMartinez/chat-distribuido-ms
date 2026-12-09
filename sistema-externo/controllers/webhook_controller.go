package controllers

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"os"
	"strings"

	"unichat/sistema-externo/dto"
	"unichat/sistema-externo/services"

	"github.com/gin-gonic/gin"
)

var eventsPage = template.Must(template.New("events").Parse(`<!doctype html>
<html lang="es">
<head>
	<meta charset="utf-8">
	<meta http-equiv="refresh" content="3">
	<title>Eventos recibidos</title>
</head>
<body>
	<h1>Eventos recibidos</h1>
	<table>
		<thead><tr><th>eventId</th><th>sala</th><th>usuario</th><th>mensaje</th><th>fecha</th><th>recibidoEn</th></tr></thead>
		<tbody>
		{{range .}}
		<tr><td>{{.EventID}}</td><td>{{.Sala}}</td><td>{{.Usuario}}</td><td>{{.Mensaje}}</td><td>{{.Fecha}}</td><td>{{.RecibidoEn}}</td></tr>
		{{else}}
		<tr><td colspan="6">No hay eventos</td></tr>
		{{end}}
		</tbody>
	</table>
</body>
</html>`))

type WebhookController struct {
	service *services.WebhookService
}

func NewWebhookController(service *services.WebhookService) *WebhookController {
	return &WebhookController{service: service}
}

func (h *WebhookController) RegisterRoutes(router *gin.Engine) {
	router.GET("/", h.Page)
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
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.EventID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "eventId is required"})
		return
	}
	created, err := h.service.Receive(c.Request.Context(), request)
	if err != nil {
		log.Printf("Discord delivery failed eventId=%q: %v", request.EventID, err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "external delivery failed"})
		return
	}
	c.JSON(http.StatusAccepted, dto.WebhookResponse{EventID: request.EventID, Duplicate: !created})
}

func (h *WebhookController) List(c *gin.Context) {
	events := h.service.List()
	c.JSON(http.StatusOK, gin.H{"total": len(events), "events": events})
}

func (h *WebhookController) Page(c *gin.Context) {
	var body bytes.Buffer
	if err := eventsPage.Execute(&body, h.service.List()); err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", body.Bytes())
}
