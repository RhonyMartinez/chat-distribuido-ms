package dto

type CreateRoomRequest struct {
	Name                string `json:"name" binding:"required"`
	NotificationsActive bool   `json:"notificationsActive"`
}

type JoinRoomRequest struct {
	Username string `json:"username" binding:"required"`
}

type UpdateNotificationsRequest struct {
	NotificationsActive *bool `json:"notificationsActive" binding:"required"`
}
