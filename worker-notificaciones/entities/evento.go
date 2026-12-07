package entities

type Event struct {
	EventID   string `json:"eventId"`
	Sala      string `json:"sala"`
	Usuario   string `json:"usuario"`
	Mensaje   string `json:"mensaje"`
	Fecha     string `json:"fecha"`
	Notificar bool   `json:"notificar"`
}
