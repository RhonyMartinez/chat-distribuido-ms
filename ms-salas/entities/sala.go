package entities

type Room struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Members             []string `json:"members"`
	NotificationsActive bool     `json:"notificationsActive"`
}
