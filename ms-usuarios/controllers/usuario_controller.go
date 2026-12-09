package controllers

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"unichat/ms-usuarios/dto"
	"unichat/ms-usuarios/services"
)

type UserController struct {
	service  *services.UserService
	sessions services.UserSessionStore
}

func NewUserController(service *services.UserService, sessions services.UserSessionStore) *UserController {
	return &UserController{service: service, sessions: sessions}
}

func (h *UserController) RegisterRoutes(router *gin.Engine, idempotencyMiddleware gin.HandlerFunc) {
	router.POST("/api/usuarios", idempotencyMiddleware, h.Register)
	router.GET("/api/usuarios/:nombre", h.Find)
	router.POST("/api/usuarios/:nombre/sesion", h.ClaimSession)
	router.DELETE("/api/usuarios/:nombre/sesion", h.ReleaseSession)
}

func (h *UserController) Health(c *gin.Context) {
	instance := os.Getenv("INSTANCE_ID")
	if instance == "" {
		instance = "ms-usuarios"
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "ms-usuarios", "instance": instance})
}

func (h *UserController) Register(c *gin.Context) {
	var request dto.RegisterUserRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username is required"})
		return
	}
	if strings.TrimSpace(request.Username) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username is required"})
		return
	}
	user, created, err := h.service.Register(c.Request.Context(), request.Username)
	if err != nil {
		log.Printf("user registration failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "user service unavailable"})
		return
	}
	if !created {
		c.JSON(http.StatusConflict, gin.H{"error": "username already exists", "code": "username_exists"})
		return
	}
	c.JSON(http.StatusCreated, dto.UserResponse{Username: user.Username})
}

func (h *UserController) ClaimSession(c *gin.Context) {
	var request dto.UserSessionRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.SessionID) == "" || len(request.SessionID) > 128 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}

	username := c.Param("nombre")
	_, found, err := h.service.Find(c.Request.Context(), username)
	if err != nil {
		log.Printf("user session lookup failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "user service unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}

	claimed, err := h.sessions.Claim(c.Request.Context(), username, strings.TrimSpace(request.SessionID))
	if err != nil {
		log.Printf("user session claim failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "user session service unavailable"})
		return
	}
	if !claimed {
		c.JSON(http.StatusConflict, gin.H{
			"error": "username already has an active session",
			"code":  "session_active",
		})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *UserController) ReleaseSession(c *gin.Context) {
	var request dto.UserSessionRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.SessionID) == "" || len(request.SessionID) > 128 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sessionId is required"})
		return
	}
	if err := h.sessions.Release(c.Request.Context(), c.Param("nombre"), strings.TrimSpace(request.SessionID)); err != nil {
		log.Printf("user session release failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "user session service unavailable"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *UserController) Find(c *gin.Context) {
	user, found, err := h.service.Find(c.Request.Context(), c.Param("nombre"))
	if err != nil {
		log.Printf("user lookup failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "user service unavailable"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	instance := os.Getenv("INSTANCE_ID")
	if instance == "" {
		instance = "ms-usuarios"
	}
	c.JSON(http.StatusOK, gin.H{"user": dto.UserResponse{Username: user.Username}, "instance": instance})
}
