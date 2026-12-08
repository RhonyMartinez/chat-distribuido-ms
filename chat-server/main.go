package main

import (
	"log"

	"unichat/chat-server/controllers"
	"unichat/chat-server/services"

	"github.com/gin-gonic/gin"
)

func main() {
	hub := services.NewChatHub()
	router := gin.Default()
	router.GET("/health", controllers.Health)
	router.GET("/ws", controllers.WebSocket(hub))
	log.Printf("chat-server %s escuchando en :8080", services.InstanceID())
	if err := router.Run(":" + services.Port()); err != nil {
		log.Fatalf("no fue posible iniciar chat-server: %v", err)
	}
}
