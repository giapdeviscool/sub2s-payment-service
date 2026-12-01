package subscription

import "time"

type Status string

const (
	StatusActive   Status = "active"
	StatusPastDue  Status = "past_due"
	StatusCanceled Status = "canceled"
	StatusTrialing Status = "trialing"
	StatusUnpaid   Status = "unpaid"
)

// Subscription represents subscriptions data in the subscription domain.
type Subscription struct {
	ID                           string     `json:"id"`
	CustomerID                   string     `json:"customerId"`
	PlanID                       string     `json:"planId"`
	Status                       Status     `json:"status"`
	PaddleSubscriptionID         string     `json:"paddleSubscriptionId"`
	CurrentPeriodStart           time.Time  `json:"currentPeriodStart"`
	CurrentPeriodEnd             time.Time  `json:"currentPeriodEnd"`
	CancelAtPeriodEnd            bool       `json:"cancelAtPeriodEnd"`
	TrialEndsAt                  *time.Time `json:"trialEndsAt"`
	LastProviderEventID          *string    `json:"-"`
	LastProviderEventEnvironment *string    `json:"-"`
	LastProviderEventOccurredAt  *time.Time `json:"-"`
}
