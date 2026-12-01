package idempotency

import (
	"encoding/json"
	"time"
)

type Status string

const (
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
)

type Operation string

const (
	OperationCheckout Operation = "checkout"
	OperationPortal   Operation = "portal"
	OperationCharge   Operation = "charge"
)

// IdempotencyRecord represents idempotency_records data in the idempotency domain.
type IdempotencyRecord struct {
	ID                 string          `json:"id"`
	ClientID           string          `json:"clientId"`
	Operation          Operation       `json:"operation"`
	Key                string          `json:"-"`
	RequestHash        string          `json:"-"`
	Status             Status          `json:"status"`
	HTTPStatus         *int32          `json:"httpStatus"`
	Response           json.RawMessage `json:"-"`
	CreatedAt          time.Time       `json:"createdAt"`
	ExpiresAt          time.Time       `json:"expiresAt"`
	LeaseToken         *string         `json:"-"`
	LeaseExpiresAt     *time.Time      `json:"-"`
	AttemptCount       int32           `json:"attemptCount"`
	RecoveryRequired   bool            `json:"-"`
	ProviderResourceID *string         `json:"-"`
	LastError          *string         `json:"-"`
	UpdatedAt          time.Time       `json:"updatedAt"`
}
