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
	"unichat/ms-usuarios/database"
	"unichat/ms-usuarios/idempotency"
	"unichat/ms-usuarios/repositories"
	"unichat/ms-usuarios/services"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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

	pool, err := database.Connect(ctx, config.Env("DATABASE_URL", "postgres://unichat:unichat@localhost:5432/usuarios_db?sslmode=disable"), 8)
	if err != nil {
		log.Fatalf("no fue posible conectar con PostgreSQL: %v", err)
	}
	defer pool.Close()
	if err := repositories.MigrateUsers(ctx, pool); err != nil {
		log.Fatalf("no fue posible preparar la base de datos de usuarios: %v", err)
	}

	redisOptions, err := redis.ParseURL(config.Env("REDIS_URL", "redis://localhost:6379"))
	if err != nil {
		log.Fatalf("REDIS_URL inválida: %v", err)
	}
	userRedis := redis.NewClient(redisOptions)
	if err := userRedis.Ping(ctx).Err(); err != nil {
		_ = userRedis.Close()
		log.Fatalf("no fue posible conectar con Redis para migrar usuarios existentes: %v", err)
	}
	defer func() {
		if err := userRedis.Close(); err != nil {
			log.Printf("no fue posible cerrar Redis de sesiones: %v", err)
		}
	}()
	migrated, err := repositories.MigrateLegacyUsersFromRedis(ctx, pool, userRedis)
	if err != nil {
		log.Fatalf("no fue posible migrar usuarios existentes desde Redis: %v", err)
	}
	log.Printf("usuarios existentes importados desde Redis a PostgreSQL: %d", migrated)

	repository := repositories.NewPostgresUserRepository(pool)
	service := services.NewUserService(repository)
	sessionRepository := repositories.NewRedisUserSessionRepository(userRedis)
	controller := controllers.NewUserController(service, sessionRepository)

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
