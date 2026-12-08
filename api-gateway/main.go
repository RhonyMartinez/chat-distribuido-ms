package main

import (
	"context"
	"log"

	"github.com/gin-gonic/gin"
	"unichat/api-gateway/config"
	"unichat/api-gateway/consul"
	"unichat/api-gateway/controllers"
)

func main() {
	instanceID := config.Env("INSTANCE_ID", "api-gateway")
	consulClient, err := consul.NuevoCliente(config.Env("CONSUL_ADDR", "http://localhost:8500"))
	if err != nil {
		log.Fatalf("configuración inválida de Consul: %v", err)
	}

	router := gin.Default()
	router.GET("/health", func(c *gin.Context) {
		c.Header("X-Gateway", instanceID)
		c.JSON(200, gin.H{"estado": "UP", "instancia": instanceID})
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	balancers := make(map[string]*consul.Balanceador)
	for _, route := range config.Routes() {
		balancer := consul.NuevoBalanceador(consulClient, route.Service)
		balancers[route.Service] = balancer
		go balancer.Observar(ctx)
		handler := controllers.NewServiceProxyController(balancer, instanceID).Handler()
		router.Any(route.Prefix, handler)
		router.Any(route.Prefix+"/*rest", handler)
	}

	router.GET("/gateway/instancias", func(c *gin.Context) {
		instances := make(map[string][]consul.Instancia, len(balancers))
		for service, balancer := range balancers {
			instances[service] = balancer.Instancias()
		}
		c.JSON(200, gin.H{"gateway": instanceID, "servicios": instances})
	})

	port := config.Env("PORT", "8080")
	log.Printf("API Gateway %s escuchando en :%s", instanceID, port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("no fue posible iniciar API Gateway: %v", err)
	}
}
