package entities

const (
	EventTypeMessage = "mensaje"
	EventTypeEntry   = "entrada"
	EventTypeExit    = "salida"
)

type MessageEvent struct {
	EventID   string `json:"eventId"`
	Tipo      string `json:"tipo,omitempty"`
	Sala      string `json:"sala"`
	Usuario   string `json:"usuario"`
	Mensaje   string `json:"mensaje"`
	Fecha     string `json:"fecha"`
	Notificar bool   `json:"notificar"`
}
