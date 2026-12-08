package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"unichat/chat-server/consul"
	"unichat/chat-server/controllers"
	"unichat/chat-server/repositories"
	"unichat/chat-server/services"
)

func main() {
	instanceID := env("INSTANCE_ID", "chat-server")
	redisOptions, err := redis.ParseURL(env("REDIS_URL", "redis://localhost:6379"))
	if err != nil {
		log.Fatalf("REDIS_URL inválida: %v", err)
	}
	redisClient := redis.NewClient(redisOptions)
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("no fue posible cerrar Redis: %v", err)
		}
	}()

	startupContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := redisClient.Ping(startupContext).Err(); err != nil {
		cancel()
		log.Fatalf("no fue posible conectar con Redis: %v", err)
	}
	publisher, err := services.NewRabbitMQPublisher(startupContext, env("RABBITMQ_URL", ""))
	cancel()
	if err != nil {
		log.Fatalf("no fue posible iniciar el publicador RabbitMQ: %v", err)
	}
	defer func() {
		if err := publisher.Close(); err != nil {
			log.Printf("no fue posible cerrar RabbitMQ: %v", err)
		}
	}()

	roomClient, err := repositories.NewRoomClient(env("ROOMS_SERVICE_URL", "http://ms-salas:8080"))
	if err != nil {
		log.Fatalf("ROOMS_SERVICE_URL inválida: %v", err)
	}
	hub := services.NewRedisHub(redisClient)
	chatService := services.NewChatService(
		roomClient,
		publisher,
		hub,
		repositories.NewMessageKeyStore(redisClient),
		instanceID,
	)
	controller := controllers.NewChatController(chatService, hub, instanceID)

	router := gin.Default()
	router.GET("/health", controller.Health)
	controller.RegisterRoutes(router)
	if err := consul.RegistrarDesdeEntorno(context.Background(), "chat-server", instanceID); err != nil {
		log.Fatalf("no fue posible registrar chat-server en Consul: %v", err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("chat-server escuchando en :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar chat-server: %v", err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
