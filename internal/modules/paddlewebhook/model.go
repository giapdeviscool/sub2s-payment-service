package paddlewebhook

import (
	"encoding/json"
	"time"
)

type Status string

const (
	StatusPending    Status = "pending"
	StatusProcessing Status = "processing"
	StatusProcessed  Status = "processed"
	StatusFailed     Status = "failed"
	StatusIgnored    Status = "ignored"
)

// ProviderEvent represents provider_events data in the paddlewebhook domain.
type ProviderEvent struct {
	ID             string          `json:"id"`
	Environment    string          `json:"environment"`
	EventID        string          `json:"eventId"`
	EventType      string          `json:"eventType"`
	EntityID       *string         `json:"entityId"`
	ClientID       *string         `json:"clientId"`
	OccurredAt     time.Time       `json:"occurredAt"`
	ReceivedAt     time.Time       `json:"receivedAt"`
	RawBody        string          `json:"-"`
	Payload        json.RawMessage `json:"payload"`
	Status         Status          `json:"status"`
	AttemptCount   int32           `json:"attemptCount"`
	NextRetryAt    *time.Time      `json:"nextRetryAt"`
	LeaseToken     *string         `json:"-"`
	LeaseExpiresAt *time.Time      `json:"-"`
	ProcessedAt    *time.Time      `json:"processedAt"`
	LastError      *string         `json:"-"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}
