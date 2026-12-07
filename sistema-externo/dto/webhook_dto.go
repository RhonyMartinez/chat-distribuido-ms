package dto

type WebhookEvent struct {
	EventID string `json:"eventId" binding:"required"`
	Sala    string `json:"sala"`
	Usuario string `json:"usuario"`
	Mensaje string `json:"mensaje"`
	Fecha   string `json:"fecha"`
}

type WebhookResponse struct {
	EventID   string `json:"eventId"`
	Duplicate bool   `json:"duplicate"`
}
