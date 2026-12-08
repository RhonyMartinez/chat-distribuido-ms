package main

import (
	"context"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"unichat/ms-salas/config"
	"unichat/ms-salas/consul"
	"unichat/ms-salas/controllers"
	"unichat/ms-salas/idempotency"
	"unichat/ms-salas/repositories"
	"unichat/ms-salas/services"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	idempotencyStore, err := idempotency.NewRedisStore(ctx, config.Env("IDEMPOTENCY_REDIS_URL", "redis://localhost:6379/1"), "ms-salas")
	if err != nil {
		log.Fatalf("no fue posible conectar con Redis para idempotencia: %v", err)
	}
	defer func() {
		if err := idempotencyStore.Close(); err != nil {
			log.Printf("no fue posible cerrar Redis: %v", err)
		}
	}()

	service := services.NewRoomService(repositories.NewMemoryRoomRepository())
	controller := controllers.NewRoomController(service)
	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router, idempotency.Middleware(idempotencyStore))

	port := config.Env("PORT", "8080")
	if err := consul.RegistrarDesdeEntorno(context.Background(), "ms-salas", "ms-salas"); err != nil {
		log.Fatalf("no fue posible registrar ms-salas en Consul: %v", err)
	}
	log.Printf("ms-salas escuchando en :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar ms-salas: %v", err)
	}
}
