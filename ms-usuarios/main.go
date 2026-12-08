package main

import (
	"context"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"unichat/ms-usuarios/config"
	"unichat/ms-usuarios/consul"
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

	redisOptions, err := redis.ParseURL(config.Env("REDIS_URL", "redis://localhost:6379"))
	if err != nil {
		log.Fatalf("REDIS_URL inválida: %v", err)
	}
	userRedis := redis.NewClient(redisOptions)
	if err := userRedis.Ping(ctx).Err(); err != nil {
		log.Fatalf("no fue posible conectar con Redis para los usuarios: %v", err)
	}
	defer func() {
		if err := userRedis.Close(); err != nil {
			log.Printf("no fue posible cerrar Redis de usuarios: %v", err)
		}
	}()

	repository := repositories.NewRedisUserRepository(userRedis)
	service := services.NewUserService(repository)
	controller := controllers.NewUserController(service)

	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router, idempotency.Middleware(idempotencyStore))
	port := config.Env("PORT", "8080")
	if err := consul.RegistrarDesdeEntorno(context.Background(), "ms-usuarios", "ms-usuarios"); err != nil {
		log.Fatalf("no fue posible registrar ms-usuarios en Consul: %v", err)
	}
	log.Printf("ms-usuarios escuchando en :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar ms-usuarios: %v", err)
	}
}
