package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/chat-server/controllers"
)

func main() {
	router := gin.Default()
	router.GET("/health", controllers.Health)
	log.Println("chat-server escuchando en :8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("no fue posible iniciar chat-server: %v", err)
	}
}
