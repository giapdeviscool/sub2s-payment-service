package customer

import "time"

// Customer represents customers data in the customer domain.
type Customer struct {
	ID               string    `json:"id"`
	Email            string    `json:"email"`
	PaddleCustomerID string    `json:"paddleCustomerId"`
	CreatedAt        time.Time `json:"createdAt"`
}

// CustomerMapping represents customer_mappings data in the customer domain.
type CustomerMapping struct {
	ID             string    `json:"id"`
	CustomerID     string    `json:"customerId"`
	ClientID       string    `json:"clientId"`
	ExternalUserID string    `json:"externalUserId"`
	CreatedAt      time.Time `json:"createdAt"`
}
