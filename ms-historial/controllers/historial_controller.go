package controllers

import (
	"log"
	"net/http"
	"strconv"

	"unichat/ms-historial/entities"
	"unichat/ms-historial/services"

	"github.com/gin-gonic/gin"
)

type HistoryController struct {
	service *services.HistoryService
}

func NewHistoryController(service *services.HistoryService) *HistoryController {
	return &HistoryController{service: service}
}

func (h *HistoryController) RegisterRoutes(router *gin.Engine) {
	router.GET("/api/historial/:sala", h.List)
}

type historyResponse struct {
	Sala         string             `json:"sala"`
	Pagina       int                `json:"pagina"`
	Limite       int                `json:"limite"`
	Total        int                `json:"total"`
	TotalPaginas int                `json:"totalPaginas"`
	Mensajes     []entities.Message `json:"mensajes"`
}

func (h *HistoryController) List(c *gin.Context) {
	page, err := queryPositiveInt(c, "pagina", 1)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "pagina must be a positive integer"})
		return
	}
	limit, err := queryPositiveInt(c, "limite", 50)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limite must be a positive integer"})
		return
	}
	if limit > 100 {
		limit = 100
	}

	room := c.Param("sala")
	messages, total, err := h.service.Page(c.Request.Context(), room, page, limit)
	if err != nil {
		log.Printf("history query failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "history service unavailable"})
		return
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + limit - 1) / limit
	}
	c.JSON(http.StatusOK, historyResponse{
		Sala:         room,
		Pagina:       page,
		Limite:       limit,
		Total:        total,
		TotalPaginas: totalPages,
		Mensajes:     messages,
	})
}

func queryPositiveInt(c *gin.Context, key string, fallback int) (int, error) {
	raw, exists := c.GetQuery(key)
	if !exists {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, strconv.ErrSyntax
	}
	return value, nil
}
