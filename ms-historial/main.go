package main

import (
	"log"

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
	log.Println("ms-historial escuchando en :8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("no fue posible iniciar ms-historial: %v", err)
	}
}
