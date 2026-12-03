package main

import (
	"log"

	"github.com/gin-gonic/gin"
	"unichat/api-gateway/config"
	"unichat/api-gateway/controllers"
	"unichat/api-gateway/proxy"
)

func main() {
	router := gin.Default()
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"estado": "UP", "instancia": config.InstanceID()})
	})

	for _, route := range config.Routes() {
		upstreams, err := proxy.NewGroup(route.Env, route.Fallback)
		if err != nil {
			log.Fatalf("configuración inválida para %s: %v", route.Prefix, err)
		}
		handler := controllers.NewProxyController(upstreams).Handler()
		router.Any(route.Prefix, handler)
		router.Any(route.Prefix+"/*rest", handler)
	}

	port := config.Env("PORT", "8080")
	log.Printf("API Gateway %s escuchando en :%s", config.InstanceID(), port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar API Gateway: %v", err)
	}
}
