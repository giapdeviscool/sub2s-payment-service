package session

type LoginRequest struct {
	Username *string `json:"username" validate:"required" example:"admin"`
	Password *string `json:"password" validate:"required" format:"password" example:"your-local-password"`
}

type LoginResponse struct {
	Token string `json:"token"`
}
