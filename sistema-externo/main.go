package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/sistema-externo/controllers"
	"unichat/sistema-externo/repositories"
	"unichat/sistema-externo/services"
)

func main() {
	discordNotifier, err := services.NewDiscordNotifierFromEnv()
	if err != nil {
		log.Fatalf("invalid Discord webhook configuration: %v", err)
	}
	var notifier services.EventNotifier
	if discordNotifier != nil {
		notifier = discordNotifier
		log.Println("Discord webhook enabled")
	} else {
		log.Println("Discord webhook disabled")
	}

	service := services.NewWebhookService(repositories.NewMemoryEventRepository(), notifier)
	controller := controllers.NewWebhookController(service)
	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router)

	log.Println("sistema-externo escuchando en :8080")
	if err := router.Run(":8080"); err != nil {
		log.Fatalf("no fue posible iniciar sistema-externo: %v", err)
	}
}
