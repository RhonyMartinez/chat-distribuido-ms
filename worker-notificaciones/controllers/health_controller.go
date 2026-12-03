package controllers

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func Health(c *gin.Context) {
	instance := os.Getenv("INSTANCE_ID")
	if instance == "" {
		instance = "worker-notificaciones-1"
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "worker-notificaciones", "instance": instance})
}
