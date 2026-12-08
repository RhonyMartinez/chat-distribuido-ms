package consul

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Registro struct {
	ID        string
	Nombre    string
	Direccion string
	Puerto    int
	RutaSalud string
}

type Cliente struct {
	addr string
	http *http.Client
}

func NuevoCliente(address string) (*Cliente, error) {
	parsed, err := url.Parse(strings.TrimRight(address, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("dirección de Consul inválida: %q", address)
	}
	return &Cliente{addr: strings.TrimRight(address, "/"), http: &http.Client{Timeout: 3 * time.Second}}, nil
}

func RegistrarDesdeEntorno(ctx context.Context, serviceName, defaultID string) error {
	address := os.Getenv("CONSUL_ADDR")
	if address == "" {
		return nil
	}
	instanceID := os.Getenv("INSTANCE_ID")
	if instanceID == "" {
		instanceID = defaultID
	}
	serviceAddress := os.Getenv("CONSUL_SERVICE_ADDRESS")
	if serviceAddress == "" {
		serviceAddress = instanceID
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil {
		return fmt.Errorf("PORT inválido para registrar %s en Consul: %w", serviceName, err)
	}
	client, err := NuevoCliente(address)
	if err != nil {
		return err
	}
	return client.RegistrarConReintentos(ctx, Registro{
		ID:        instanceID,
		Nombre:    serviceName,
		Direccion: serviceAddress,
		Puerto:    portNumber,
		RutaSalud: "/health",
	})
}

func (c *Cliente) RegistrarConReintentos(ctx context.Context, registro Registro) error {
	if registro.ID == "" || registro.Nombre == "" || registro.Direccion == "" || registro.Puerto < 1 {
		return fmt.Errorf("registro de Consul incompleto")
	}
	if registro.RutaSalud == "" {
		registro.RutaSalud = "/health"
	}
	checkURL := (&url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(registro.Direccion, strconv.Itoa(registro.Puerto)),
		Path:   registro.RutaSalud,
	}).String()
	payload := map[string]any{
		"ID":      registro.ID,
		"Name":    registro.Nombre,
		"Address": registro.Direccion,
		"Port":    registro.Puerto,
		"Meta":    map[string]string{"instancia": registro.ID},
		"Check": map[string]string{
			"HTTP":                           checkURL,
			"Interval":                       "2s",
			"Timeout":                        "1s",
			"DeregisterCriticalServiceAfter": "1m",
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("serializar registro de Consul: %w", err)
	}
	endpoint := c.addr + "/v1/agent/service/register"
	var lastErr error
	for attempt := 1; attempt <= 30; attempt++ {
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(body))
		if requestErr != nil {
			return fmt.Errorf("crear solicitud de registro en Consul: %w", requestErr)
		}
		request.Header.Set("Content-Type", "application/json")
		response, requestErr := c.http.Do(request)
		if requestErr == nil {
			if response.StatusCode == http.StatusOK {
				response.Body.Close()
				return nil
			}
			message, _ := io.ReadAll(io.LimitReader(response.Body, 512))
			response.Body.Close()
			lastErr = fmt.Errorf("Consul devolvió HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
		} else {
			lastErr = requestErr
		}
		if attempt == 30 {
			break
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return fmt.Errorf("no se pudo registrar %s en Consul tras 30 intentos: %w", registro.ID, lastErr)
}

func (c *Cliente) DarDeBaja(ctx context.Context, id string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, c.addr+"/v1/agent/service/deregister/"+url.PathEscape(id), nil)
	if err != nil {
		return fmt.Errorf("crear solicitud de baja en Consul: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("dar de baja %s en Consul: %w", id, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return fmt.Errorf("Consul devolvió HTTP %d al dar de baja %s: %s", response.StatusCode, id, strings.TrimSpace(string(message)))
	}
	return nil
}
