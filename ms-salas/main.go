package main

import (
	"context"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"unichat/ms-salas/config"
	"unichat/ms-salas/consul"
	"unichat/ms-salas/controllers"
	"unichat/ms-salas/database"
	"unichat/ms-salas/idempotency"
	"unichat/ms-salas/repositories"
	"unichat/ms-salas/services"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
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

	pool, err := database.Connect(ctx, config.Env("DATABASE_URL", "postgres://unichat:unichat@localhost:5432/salas_db?sslmode=disable"), 8)
	if err != nil {
		log.Fatalf("no fue posible conectar con PostgreSQL: %v", err)
	}
	defer pool.Close()
	if err := repositories.MigrateRooms(ctx, pool); err != nil {
		log.Fatalf("no fue posible preparar la base de datos de salas: %v", err)
	}

	service := services.NewRoomService(repositories.NewPostgresRoomRepository(pool))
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
