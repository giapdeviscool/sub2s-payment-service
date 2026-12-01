package checkout

import "time"

type Status string

const (
	StatusPending   Status = "pending"
	StatusCompleted Status = "completed"
	StatusExpired   Status = "expired"
)

// CheckoutSession represents checkout_sessions data in the checkout domain.
type CheckoutSession struct {
	ID                  string    `json:"id"`
	ClientID            string    `json:"clientId"`
	CustomerID          string    `json:"customerId"`
	PlanID              string    `json:"planId"`
	PaddleTransactionID string    `json:"paddleTransactionId"`
	Status              Status    `json:"status"`
	SuccessURL          string    `json:"successUrl"`
	CancelURL           string    `json:"cancelUrl"`
	ExpiresAt           time.Time `json:"expiresAt"`
	CreatedAt           time.Time `json:"createdAt"`
}
