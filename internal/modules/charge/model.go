package charge

import "time"

type Status string

const (
	StatusProcessing     Status = "processing"
	StatusPending        Status = "pending"
	StatusScheduled      Status = "scheduled"
	StatusPaid           Status = "paid"
	StatusPaymentFailed  Status = "payment_failed"
	StatusCreationFailed Status = "creation_failed"
)

type EffectiveFrom string

const (
	EffectiveFromImmediately       EffectiveFrom = "immediately"
	EffectiveFromNextBillingPeriod EffectiveFrom = "next_billing_period"
)

// Charge represents charges data in the charge domain.
type Charge struct {
	ID                          string        `json:"id"`
	ClientID                    string        `json:"clientId"`
	SubscriptionID              string        `json:"subscriptionId"`
	PlanID                      string        `json:"planId"`
	CustomerID                  string        `json:"customerId"`
	ExternalUserID              string        `json:"externalUserId"`
	Environment                 string        `json:"environment"`
	Amount                      int64         `json:"amount"`
	Currency                    string        `json:"currency"`
	Description                 string        `json:"description"`
	EffectiveFrom               EffectiveFrom `json:"effectiveFrom"`
	Status                      Status        `json:"status"`
	IdempotencyKey              *string       `json:"-"`
	RequestHash                 string        `json:"-"`
	PaddleTransactionID         *string       `json:"paddleTransactionId"`
	PaddleTransactionItemID     *string       `json:"paddleTransactionItemId"`
	PaddlePriceID               *string       `json:"paddlePriceId"`
	LastProviderEventID         *string       `json:"-"`
	LastProviderEventOccurredAt *time.Time    `json:"-"`
	RecoveryRequired            bool          `json:"-"`
	LastError                   *string       `json:"-"`
	FailureCode                 *string       `json:"failureCode"`
	FailureMessage              *string       `json:"failureMessage"`
	PaidAt                      *time.Time    `json:"paidAt"`
	FailedAt                    *time.Time    `json:"failedAt"`
	CreatedAt                   time.Time     `json:"createdAt"`
	UpdatedAt                   time.Time     `json:"updatedAt"`
}
