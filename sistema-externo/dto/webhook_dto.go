package dto

type WebhookEvent struct {
	EventID string `json:"eventId" binding:"required"`
	RoomID  string `json:"roomId"`
	User    string `json:"user"`
	Message string `json:"message"`
	Date    string `json:"date"`
}

type WebhookResponse struct {
	EventID   string `json:"eventId"`
	Duplicate bool   `json:"duplicate"`
}
