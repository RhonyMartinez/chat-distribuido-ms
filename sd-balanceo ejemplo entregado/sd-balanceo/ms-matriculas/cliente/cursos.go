// Package cliente es el acceso a datos REMOTOS de ms-matriculas: llama a
// ms-cursos eligiendo instancia con el balanceador de Consul (balanceo del
// lado del cliente).
package cliente

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"

	"sd-balanceo/ms-matriculas/consul"
	"sd-balanceo/ms-matriculas/modelo"
	"sd-balanceo/ms-matriculas/web"
)

// CursoRemoto es la vista que ms-matriculas tiene de un curso de ms-cursos.
type CursoRemoto struct {
	ID          int64  `json:"id"`
	Codigo      string `json:"codigo"`
	Nombre      string `json:"nombre"`
	Cupo        int    `json:"cupo"`
	Inscritos   int    `json:"inscritos"`
	Disponibles int    `json:"disponibles"`
}

// Cursos es el contrato para hablar con ms-cursos. Cada método
// devuelve también la instancia de ms-cursos que respondió, para poder
// observar el balanceo entre servicios.
type Cursos interface {
	Obtener(ctx context.Context, id int64) (CursoRemoto, string, error)
	Reservar(ctx context.Context, id int64) (string, error)
	Liberar(ctx context.Context, id int64) (string, error)
}

// CursosHTTP llama a ms-cursos directamente (sin pasar por el
// gateway): pide a Consul la siguiente instancia sana y le envía la petición.
type CursosHTTP struct {
	balanceador *consul.Balanceador
	http        *http.Client
}

// NuevoCursosHTTP crea el cliente.
func NuevoCursosHTTP(b *consul.Balanceador) *CursosHTTP {
	return &CursosHTTP{
		balanceador: b,
		http: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				DialContext:         (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				MaxIdleConns:        200,
				MaxIdleConnsPerHost: 100,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

func (c *CursosHTTP) Obtener(ctx context.Context, id int64) (CursoRemoto, string, error) {
	var curso CursoRemoto
	inst, err := c.hacer(ctx, http.MethodGet, fmt.Sprintf("/cursos/%d", id), &curso)
	return curso, inst, err
}

func (c *CursosHTTP) Reservar(ctx context.Context, id int64) (string, error) {
	return c.hacer(ctx, http.MethodPost, fmt.Sprintf("/cursos/%d/reservas", id), nil)
}

func (c *CursosHTTP) Liberar(ctx context.Context, id int64) (string, error) {
	return c.hacer(ctx, http.MethodDelete, fmt.Sprintf("/cursos/%d/reservas", id), nil)
}

// hacer elige instancia, envía la petición y traduce la respuesta a errores
// de dominio. No reintenta: así, en el escenario de caída, se ve la ventana
// de errores mientras Consul detecta la instancia muerta.
func (c *CursosHTTP) hacer(ctx context.Context, metodo, ruta string, salida any) (string, error) {
	destino, err := c.balanceador.Siguiente()
	if err != nil {
		return "", fmt.Errorf("%w: %v", modelo.ErrCursosNoDisponible, err)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, destino.URL+ruta, nil)
	if err != nil {
		return destino.ID, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return destino.ID, fmt.Errorf("%w: %s: %v", modelo.ErrCursosNoDisponible, destino.ID, err)
	}
	defer resp.Body.Close()

	inst := resp.Header.Get(web.HeaderInstancia)
	if inst == "" {
		inst = destino.ID
	}

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		if salida != nil {
			if err := json.NewDecoder(resp.Body).Decode(salida); err != nil {
				return inst, fmt.Errorf("respuesta inválida de ms-cursos: %w", err)
			}
		}
		return inst, nil
	case resp.StatusCode == http.StatusNotFound:
		return inst, modelo.ErrCursoNoExiste
	case resp.StatusCode == http.StatusConflict:
		return inst, modelo.ErrSinCupo
	default:
		return inst, fmt.Errorf("%w: %s respondió %d", modelo.ErrCursosNoDisponible, inst, resp.StatusCode)
	}
}
