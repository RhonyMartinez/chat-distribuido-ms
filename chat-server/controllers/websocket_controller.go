package controllers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"unichat/chat-server/entities"
	"unichat/chat-server/services"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

func nuevoEventID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405.000000000")))
	}
	return hex.EncodeToString(bytes)
}

func WebSocket(hub *services.ChatHub, broker *services.RedisBroker) gin.HandlerFunc {
	return func(c *gin.Context) {
		usuario := strings.TrimSpace(c.Query("usuario"))
		sala := strings.TrimSpace(c.Query("sala"))
		if usuario == "" || sala == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "se requieren usuario y sala"})
			return
		}

		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		cliente := &services.Cliente{Conn: conn, Sala: sala, Usuario: usuario}
		hub.Registrar(cliente)
		if hub.Contar(sala) == 1 {
			if err := broker.Subscribe(sala, hub.BroadcastPayload(sala)); err != nil {
				_ = conn.WriteControl(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "Redis no disponible"), time.Now().Add(time.Second))
				hub.Eliminar(cliente)
				_ = conn.Close()
				return
			}
		}
		_ = broker.RenovarPresencia(usuario, instanciaActual())

		heartbeat := time.NewTicker(10 * time.Second)
		heartbeatStop := make(chan struct{})
		defer heartbeat.Stop()
		go func() {
			for {
				select {
				case <-heartbeat.C:
					_ = broker.RenovarPresencia(usuario, instanciaActual())
				case <-heartbeatStop:
					return
				}
			}
		}()

		defer func() {
			close(heartbeatStop)
			if hub.Contar(sala) == 1 {
				broker.Unsubscribe(sala)
			}
			hub.Eliminar(cliente)
			_ = conn.Close()
		}()

		bienvenida, _ := json.Marshal(gin.H{
			"tipo":      "conexion",
			"sala":      sala,
			"usuario":   usuario,
			"instancia": instanciaActual(),
		})
		_ = conn.WriteMessage(websocket.TextMessage, bienvenida)

		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}

			var entrada struct {
				Mensaje string `json:"mensaje"`
				Tipo    string `json:"tipo"`
			}
			if err := json.Unmarshal(payload, &entrada); err != nil {
				continue
			}

			if entrada.Tipo == "typing" {
				_ = broker.MarcarEscribiendo(sala, usuario)
				evento, _ := json.Marshal(gin.H{"tipo": "typing", "sala": sala, "usuario": usuario})
				_ = broker.Publish(sala, evento)
				continue
			}
			if entrada.Tipo == "heartbeat" {
				_ = broker.RenovarPresencia(usuario, instanciaActual())
				continue
			}

			texto := strings.TrimSpace(entrada.Mensaje)
			if texto == "" {
				continue
			}
			mensaje := entities.Mensaje{
				EventID: nuevoEventID(),
				Sala:    sala,
				Usuario: usuario,
				Mensaje: texto,
				Fecha:   time.Now().UTC().Format(time.RFC3339Nano),
			}
			evento, err := json.Marshal(mensaje)
			if err == nil {
				_ = broker.Publish(sala, evento)
			}
		}
	}
}

func instanciaActual() string {
	return services.InstanceID()
}
