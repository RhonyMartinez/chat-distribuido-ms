package dto

type RegisterUserRequest struct {
	Username string `json:"username" binding:"required"`
}

type UserSessionRequest struct {
	SessionID string `json:"sessionId" binding:"required"`
}

type UserResponse struct {
	Username string `json:"username"`
	Instance string `json:"instance,omitempty"`
}
