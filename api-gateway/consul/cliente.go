package consul

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Instancia struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type Cliente struct {
	baseURL string
	http    *http.Client
}

func NuevoCliente(address string) (*Cliente, error) {
	parsed, err := url.Parse(strings.TrimRight(address, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("dirección de Consul inválida: %q", address)
	}
	return &Cliente{
		baseURL: strings.TrimRight(address, "/"),
		http:    &http.Client{Timeout: 35 * time.Second},
	}, nil
}

func (c *Cliente) InstanciasSanas(ctx context.Context, service string, index uint64) ([]Instancia, uint64, error) {
	if strings.TrimSpace(service) == "" {
		return nil, 0, fmt.Errorf("el nombre del servicio de Consul es obligatorio")
	}
	query := url.Values{
		"passing": {"true"},
		"wait":    {"30s"},
		"index":   {strconv.FormatUint(index, 10)},
	}
	endpoint := c.baseURL + "/v1/health/service/" + url.PathEscape(service) + "?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("crear consulta de Consul: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, 0, fmt.Errorf("consultar servicio %q en Consul: %w", service, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("Consul devolvió HTTP %d para el servicio %q", response.StatusCode, service)
	}

	var entries []struct {
		Node struct {
			Address string
		}
		Service struct {
			ID      string
			Address string
			Port    int
		}
	}
	if err := json.NewDecoder(response.Body).Decode(&entries); err != nil {
		return nil, 0, fmt.Errorf("decodificar instancias de %q desde Consul: %w", service, err)
	}

	instances := make([]Instancia, 0, len(entries))
	for _, entry := range entries {
		address := entry.Service.Address
		if address == "" {
			address = entry.Node.Address
		}
		if entry.Service.ID == "" || address == "" || entry.Service.Port < 1 {
			return nil, 0, fmt.Errorf("Consul devolvió una instancia incompleta para %q", service)
		}
		instances = append(instances, Instancia{
			ID:  entry.Service.ID,
			URL: "http://" + net.JoinHostPort(address, strconv.Itoa(entry.Service.Port)),
		})
	}
	sort.Slice(instances, func(i, j int) bool { return instances[i].ID < instances[j].ID })

	rawIndex := response.Header.Get("X-Consul-Index")
	if rawIndex == "" {
		return nil, 0, fmt.Errorf("Consul omitió la cabecera X-Consul-Index para %q", service)
	}
	nextIndex, err := strconv.ParseUint(rawIndex, 10, 64)
	if err != nil {
		return nil, 0, fmt.Errorf("índice X-Consul-Index inválido para %q: %w", service, err)
	}
	return instances, nextIndex, nil
}
