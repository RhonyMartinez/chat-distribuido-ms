package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/ms-usuarios/config"
	"unichat/ms-usuarios/controllers"
	"unichat/ms-usuarios/repositories"
	"unichat/ms-usuarios/services"
)

func main() {
	repository := repositories.NewMemoryUserRepository()
	service := services.NewUserService(repository)
	controller := controllers.NewUserController(service)

	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router)
	port := config.Env("PORT", "8080")
	log.Printf("ms-usuarios escuchando en :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar ms-usuarios: %v", err)
	}
}
