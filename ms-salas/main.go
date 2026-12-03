package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/ms-salas/config"
	"unichat/ms-salas/controllers"
	"unichat/ms-salas/repositories"
	"unichat/ms-salas/services"
)

func main() {
	service := services.NewRoomService(repositories.NewMemoryRoomRepository())
	controller := controllers.NewRoomController(service)
	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router)

	port := config.Env("PORT", "8080")
	log.Printf("ms-salas escuchando en :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar ms-salas: %v", err)
	}
}
