package plan

import "encoding/json"

// Plan represents plans data in the plan domain.
type Plan struct {
	ID              string          `json:"id"`
	ClientID        string          `json:"clientId"`
	Name            string          `json:"name"`
	Slug            string          `json:"slug"`
	PriceAmount     int32           `json:"priceAmount"`
	Currency        string          `json:"currency"`
	Interval        string          `json:"interval"`
	PaddlePriceID   string          `json:"paddlePriceId"`
	TrialPeriodDays int32           `json:"trialPeriodDays"`
	Metadata        json.RawMessage `json:"metadata"`
	IsActive        bool            `json:"isActive"`
}
