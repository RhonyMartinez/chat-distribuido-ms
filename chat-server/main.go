package main

import (
	"log"
	"os"

	"unichat/chat-server/controllers"
	"unichat/chat-server/services"

	"github.com/gin-gonic/gin"
)

func main() {
	hub := services.NewChatHub()
	redisURL := os.Getenv("REDIS_URL")
	broker := services.NewRedisBroker(redisURL)
	if err := broker.Ping(); err != nil {
		log.Printf("advertencia: Redis no disponible al iniciar: %v", err)
	}
	defer broker.Close()

	router := gin.Default()
	router.GET("/health", controllers.Health)
	router.GET("/ws", controllers.WebSocket(hub, broker))
	log.Printf("chat-server %s escuchando en :8080", services.InstanceID())
	if err := router.Run(":" + services.Port()); err != nil {
		log.Fatalf("no fue posible iniciar chat-server: %v", err)
	}
}
