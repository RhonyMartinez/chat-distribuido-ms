package main

import (
	"context"
	"log"
	"os"
	"time"

	"unichat/ms-historial/consul"
	"unichat/ms-historial/controllers"
	"unichat/ms-historial/database"
	"unichat/ms-historial/repositories"
	"unichat/ms-historial/services"

	"github.com/gin-gonic/gin"
)

func main() {
	startupContext, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	pool, err := database.Connect(startupContext, env("DATABASE_URL", "postgres://unichat:unichat@localhost:5433/historial_db?sslmode=disable"), 10)
	cancel()
	if err != nil {
		log.Fatalf("no fue posible conectar con PostgreSQL: %v", err)
	}
	defer pool.Close()
	if err := repositories.MigrateHistory(context.Background(), pool); err != nil {
		log.Fatalf("no fue posible preparar el historial en PostgreSQL: %v", err)
	}
	repository := repositories.NewPostgresMessageRepository(pool)
	service := services.NewHistoryService(repository)
	consumer := services.NewRabbitMQConsumer(service, "")
	go consumer.Run()

	router := gin.Default()
	router.GET("/health", controllers.Health)
	controllers.NewHistoryController(service).RegisterRoutes(router)
	if err := consul.RegistrarDesdeEntorno(context.Background(), "ms-historial", "ms-historial"); err != nil {
		log.Fatalf("no fue posible registrar ms-historial en Consul: %v", err)
	}
	log.Println("ms-historial escuchando en :8080")
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar ms-historial: %v", err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
