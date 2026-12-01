package client

import "time"

// Client represents clients data in the client domain.
type Client struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ClientID       string    `json:"clientId"`
	SecretKeyHash  string    `json:"-"`
	WebhookURL     string    `json:"webhookUrl"`
	WebhookSecret  string    `json:"-"`
	AllowedOrigins []string  `json:"allowedOrigins"`
	IsActive       bool      `json:"isActive"`
	CreatedAt      time.Time `json:"createdAt"`
	UserID         *string   `json:"userId"`
}
