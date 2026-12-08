package main

import (
	"context"
	"log"
	"os"

	"unichat/ms-historial/consul"
	"unichat/ms-historial/controllers"
	"unichat/ms-historial/repositories"
	"unichat/ms-historial/services"

	"github.com/gin-gonic/gin"
)

func main() {
	repository := repositories.NewMemoryMessageRepository()
	service := services.NewHistoryService(repository)
	consumer := services.NewRabbitMQConsumer(service, "")
	go consumer.Run()

	router := gin.Default()
	router.GET("/health", controllers.Health)
	controllers.NewHistoryController(service).RegisterRoutes(router)
	if err := consul.RegistrarDesdeEntorno(context.Background(), "ms-historial", "ms-historial"); err != nil {
		log.Fatalf("no fue posible registrar ms-historial en Consul: %v", err)
	}
	log.Println("ms-historial escuchando en :8080")
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar ms-historial: %v", err)
	}
}
