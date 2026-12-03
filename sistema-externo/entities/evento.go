package entities

type Event struct {
	EventID string `json:"eventId"`
	RoomID  string `json:"roomId"`
	User    string `json:"user"`
	Message string `json:"message"`
	Date    string `json:"date"`
}
