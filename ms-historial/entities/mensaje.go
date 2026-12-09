package entities

const (
	EventTypeMessage = "mensaje"
	EventTypeEntry   = "entrada"
	EventTypeExit    = "salida"
)

type Message struct {
	EventID string `json:"eventId"`
	Tipo    string `json:"tipo"`
	Sala    string `json:"sala"`
	Usuario string `json:"usuario"`
	Mensaje string `json:"mensaje"`
	Fecha   string `json:"fecha"`
}
