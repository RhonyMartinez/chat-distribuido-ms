package main

import (
	"log"
	"net/http"

	"unichat/worker-notificaciones/controllers"
	"unichat/worker-notificaciones/services"

	"github.com/gin-gonic/gin"
)

func main() {
	processor := services.NewWebhookProcessorFromEnv(&http.Client{}, nil)
	consumer := services.NewRabbitMQConsumer(processor, "")
	go consumer.Run()

	router := gin.Default()
	router.GET("/health", controllers.Health)
	log.Println("worker-notificaciones escuchando en :8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("no fue posible iniciar worker-notificaciones: %v", err)
	}
}
