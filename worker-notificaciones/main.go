package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/worker-notificaciones/controllers"
)

func main() {
	router := gin.Default()
	router.GET("/health", controllers.Health)
	log.Println("worker-notificaciones: esqueleto iniciado en :8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("no fue posible iniciar worker-notificaciones: %v", err)
	}
}
