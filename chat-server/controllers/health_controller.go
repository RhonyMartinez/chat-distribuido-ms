package controllers

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func Health(c *gin.Context) {
	instance := os.Getenv("INSTANCE_ID")
	if instance == "" {
		instance = "chat-server"
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "chat-server", "instance": instance})
}
