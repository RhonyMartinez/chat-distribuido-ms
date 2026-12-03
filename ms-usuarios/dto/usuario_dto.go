package dto

type RegisterUserRequest struct {
	Username string `json:"username" binding:"required"`
}

type UserResponse struct {
	Username string `json:"username"`
	Instance string `json:"instance,omitempty"`
}
