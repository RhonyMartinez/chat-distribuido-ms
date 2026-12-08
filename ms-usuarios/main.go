package main

import (
	"context"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"unichat/ms-usuarios/config"
	"unichat/ms-usuarios/controllers"
	"unichat/ms-usuarios/idempotency"
	"unichat/ms-usuarios/repositories"
	"unichat/ms-usuarios/services"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	idempotencyStore, err := idempotency.NewRedisStore(ctx, config.Env("IDEMPOTENCY_REDIS_URL", "redis://localhost:6379/1"), "ms-usuarios")
	if err != nil {
		log.Fatalf("no fue posible conectar con Redis para idempotencia: %v", err)
	}
	defer func() {
		if err := idempotencyStore.Close(); err != nil {
			log.Printf("no fue posible cerrar Redis: %v", err)
		}
	}()

	repository := repositories.NewMemoryUserRepository()
	service := services.NewUserService(repository)
	controller := controllers.NewUserController(service)

	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router, idempotency.Middleware(idempotencyStore))
	port := config.Env("PORT", "8080")
	log.Printf("ms-usuarios escuchando en :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar ms-usuarios: %v", err)
	}
}
