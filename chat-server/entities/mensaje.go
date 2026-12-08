package entities

// Mensaje representa el contrato común de los mensajes de UniChat.
type Mensaje struct {
	EventID string `json:"eventId"`
	Sala    string `json:"sala"`
	Usuario string `json:"usuario"`
	Mensaje string `json:"mensaje"`
	Fecha   string `json:"fecha"`
}
