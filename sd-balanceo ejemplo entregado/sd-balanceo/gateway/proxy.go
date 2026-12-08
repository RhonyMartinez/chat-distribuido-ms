// Proxy inverso del API Gateway: punto de entrada único que enruta por
// prefijo de ruta y balancea entre las instancias sanas de cada
// microservicio usando Consul (balanceo del lado del cliente).
package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"sd-balanceo/gateway/consul"
	"sd-balanceo/gateway/web"
)

// Ruta asocia un prefijo público con un servicio registrado en Consul.
// Ejemplo: /api/cursos → ms-cursos. El gateway quita el prefijo /api antes
// de reenviar (/api/cursos/3 → /cursos/3).
type Ruta struct {
	Prefijo  string
	Servicio string
}

type ruta struct {
	prefijo     string
	balanceador *consul.Balanceador
}

// Gateway es un http.Handler que actúa como proxy inverso.
type Gateway struct {
	id         string
	quitar     string
	rutas      []ruta
	transporte *http.Transport
	proxies    sync.Map // url de instancia → *httputil.ReverseProxy
}

// NuevoGateway crea el gateway. quitar es el prefijo que se elimina al reenviar.
func NuevoGateway(id string, cliConsul *consul.Cliente, quitar string, rutas []Ruta) *Gateway {
	g := &Gateway{
		id:     id,
		quitar: quitar,
		transporte: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			MaxIdleConns:          400,
			MaxIdleConnsPerHost:   100,
			IdleConnTimeout:       90 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
	for _, r := range rutas {
		g.rutas = append(g.rutas, ruta{
			prefijo:     strings.TrimRight(r.Prefijo, "/"),
			balanceador: consul.NuevoBalanceador(cliConsul, r.Servicio),
		})
	}
	return g
}

// Iniciar arranca la observación de Consul para cada servicio.
func (g *Gateway) Iniciar(ctx context.Context) {
	for _, r := range g.rutas {
		go r.balanceador.Observar(ctx)
	}
}

// ServeHTTP elige ruta, instancia destino y reenvía la petición.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(web.HeaderGateway, g.id)

	rt := g.buscar(r.URL.Path)
	if rt == nil {
		web.Error(w, http.StatusNotFound, "ruta no definida en el gateway")
		return
	}
	destino, err := rt.balanceador.Siguiente()
	if err != nil {
		web.Error(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	g.proxy(destino).ServeHTTP(w, r)
}

func (g *Gateway) buscar(ruta string) *ruta {
	for i := range g.rutas {
		p := g.rutas[i].prefijo
		if ruta == p || strings.HasPrefix(ruta, p+"/") {
			return &g.rutas[i]
		}
	}
	return nil
}

// proxy devuelve (y cachea) el proxy inverso para una instancia.
func (g *Gateway) proxy(destino consul.Instancia) *httputil.ReverseProxy {
	if p, ok := g.proxies.Load(destino.URL); ok {
		return p.(*httputil.ReverseProxy)
	}
	objetivo, _ := url.Parse(destino.URL)
	p := &httputil.ReverseProxy{
		Transport: g.transporte,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(objetivo)
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, g.quitar)
			pr.Out.URL.RawPath = ""
			pr.SetXForwarded()
			pr.Out.Header.Set(web.HeaderGateway, g.id)
		},
		// X-Gateway ya se puso en ServeHTTP; ReverseProxy agrega encima las
		// cabeceras del servicio (X-Instance, X-Cursos-Instance).
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// Sucede en la ventana entre la caída de una instancia y su
			// detección por Consul (≈2–4 s). No se reintenta a propósito.
			log.Printf("error reenviando a %s (%s): %v", destino.ID, destino.URL, err)
			web.JSON(w, http.StatusBadGateway, map[string]string{
				"error":     "la instancia destino no respondió",
				"instancia": destino.ID,
			})
		},
	}
	actual, _ := g.proxies.LoadOrStore(destino.URL, p)
	return actual.(*httputil.ReverseProxy)
}

// Estado describe las instancias sanas que el gateway ve por servicio.
func (g *Gateway) Estado() map[string][]consul.Instancia {
	estado := make(map[string][]consul.Instancia, len(g.rutas))
	for _, r := range g.rutas {
		estado[r.balanceador.Servicio()] = r.balanceador.Instancias()
	}
	return estado
}
