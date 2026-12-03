package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/sistema-externo/controllers"
	"unichat/sistema-externo/repositories"
	"unichat/sistema-externo/services"
)

func main() {
	service := services.NewWebhookService(repositories.NewMemoryEventRepository())
	controller := controllers.NewWebhookController(service)
	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router)

	log.Println("sistema-externo escuchando en :8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("no fue posible iniciar sistema-externo: %v", err)
	}
}
