package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/ms-historial/controllers"
)

func main() {
	router := gin.Default()
	router.GET("/health", controllers.Health)
	log.Println("ms-historial escuchando en :8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("no fue posible iniciar ms-historial: %v", err)
	}
}
