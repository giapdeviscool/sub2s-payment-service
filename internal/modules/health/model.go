package health

// Health describes the service status; Message is optional for /health.
type Health struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}
