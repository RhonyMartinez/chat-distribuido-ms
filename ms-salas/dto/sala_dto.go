package dto

type CreateRoomRequest struct {
	Name string `json:"name" binding:"required"`
}

type JoinRoomRequest struct {
	Username string `json:"username" binding:"required"`
}
