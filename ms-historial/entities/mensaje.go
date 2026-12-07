package entities

type Message struct {
	EventID string `json:"eventId"`
	Sala    string `json:"sala"`
	Usuario string `json:"usuario"`
	Mensaje string `json:"mensaje"`
	Fecha   string `json:"fecha"`
}
