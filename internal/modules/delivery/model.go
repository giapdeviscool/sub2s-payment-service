package delivery

import (
	"encoding/json"
	"time"
)

// WebhookDelivery represents webhook_deliveries data in the delivery domain.
type WebhookDelivery struct {
	ID              string          `json:"id"`
	EventID         string          `json:"eventId"`
	ClientID        string          `json:"clientId"`
	EventType       string          `json:"eventType"`
	Payload         json.RawMessage `json:"payload"`
	HTTPStatus      *int32          `json:"httpStatus"`
	AttemptCount    int32           `json:"attemptCount"`
	NextRetryAt     *time.Time      `json:"nextRetryAt"`
	DeliveredAt     *time.Time      `json:"deliveredAt"`
	CreatedAt       time.Time       `json:"createdAt"`
	LeaseToken      *string         `json:"-"`
	LeaseExpiresAt  *time.Time      `json:"-"`
	LastAttemptAt   *time.Time      `json:"lastAttemptAt"`
	LastError       *string         `json:"-"`
	UpdatedAt       time.Time       `json:"updatedAt"`
	ProviderEventID *string         `json:"-"`
	SubjectID       *string         `json:"subjectId"`
}
