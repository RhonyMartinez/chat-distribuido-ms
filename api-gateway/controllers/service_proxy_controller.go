package controllers

import (
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/gin-gonic/gin"
	"unichat/api-gateway/consul"
)

type ServiceProxyController struct {
	balancer  *consul.Balanceador
	gatewayID string
}

func NewServiceProxyController(balancer *consul.Balanceador, gatewayID string) *ServiceProxyController {
	return &ServiceProxyController{balancer: balancer, gatewayID: gatewayID}
}

func (h *ServiceProxyController) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		instance, err := h.balancer.Siguiente()
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "no healthy upstream instances"})
			return
		}
		target, err := url.Parse(instance.URL)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "invalid upstream instance"})
			return
		}

		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
			c.JSON(http.StatusBadGateway, gin.H{"error": "upstream unavailable", "instance": instance.ID})
		}
		c.Header("X-Gateway", h.gatewayID)
		proxy.ServeHTTP(c.Writer, c.Request)
	}
}
