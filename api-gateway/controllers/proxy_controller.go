package controllers

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync/atomic"

	"github.com/gin-gonic/gin"
)

type ProxyController struct {
	targets []*url.URL
	next    atomic.Uint64
}

func NewProxyController(targets []*url.URL) *ProxyController {
	return &ProxyController{targets: targets}
}

func (h *ProxyController) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		index := h.next.Add(1) - 1
		target := h.targets[index%uint64(len(h.targets))] //! rr
		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
			c.JSON(http.StatusBadGateway, gin.H{"error": "upstream unavailable", "detail": err.Error()})
		}
		proxy.ServeHTTP(c.Writer, c.Request)
	}
}
