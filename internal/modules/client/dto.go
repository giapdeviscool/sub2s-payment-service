package client

import (
	"bytes"
	"encoding/json"
	"errors"
)

type CreateRequest struct {
	Name           string   `json:"name" validate:"required" minLength:"1" maxLength:"100" example:"My application"`
	WebhookURL     string   `json:"webhookUrl" validate:"required" maxLength:"255" example:"https://example.com/webhooks/payments"`
	AllowedOrigins []string `json:"allowedOrigins" example:"https://example.com"`
	// Optional owner UUID. Only admins can assign another owner.
	UserID *string `json:"userId" format:"uuid"`
}

type UpdateRequest struct {
	Name           *string   `json:"name" minLength:"1" maxLength:"100" example:"My application"`
	WebhookURL     *string   `json:"webhookUrl" maxLength:"255" example:"https://example.com/webhooks/payments"`
	AllowedOrigins *[]string `json:"allowedOrigins" example:"https://example.com"`
	IsActive       *bool     `json:"isActive" example:"true"`
	// Optional new owner UUID. Only admins can change ownership.
	UserID *string `json:"userId" format:"uuid"`
}

type ListResponse struct {
	Clients []Listed `json:"clients"`
}

// Optional patch fields may be absent, but null must not silently act as an
// omitted field (notably for ownership and activation changes).
func (r *UpdateRequest) UnmarshalJSON(data []byte) error {
	type plain UpdateRequest
	var decoded plain
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errors.New("patch fields must not be null")
		}
	}
	*r = UpdateRequest(decoded)
	return nil
}

type View struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	ClientID       string   `json:"clientId"`
	WebhookURL     string   `json:"webhookUrl"`
	AllowedOrigins []string `json:"allowedOrigins"`
	IsActive       bool     `json:"isActive"`
	UserID         *string  `json:"userId"`
}

type Created struct {
	View
	SecretKey     string `json:"secretKey"`
	WebhookSecret string `json:"webhookSecret"`
}

type Rotated struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ClientID  string `json:"clientId"`
	SecretKey string `json:"secretKey"`
}

type Owner struct {
	Username string `json:"username"`
}

type Listed struct {
	View
	CreatedAt string `json:"createdAt"`
	// A non-nil pointer to nil produces user:null for an admin's unowned client;
	// nil omits user entirely for the legacy developer response.
	User **Owner `json:"user,omitempty"`
}

func view(client Client) View {
	origins := client.AllowedOrigins
	// Fastify serialized the legacy nullable TEXT[] as [] in dashboard responses.
	if origins == nil {
		origins = []string{}
	}
	return View{ID: client.ID, Name: client.Name, ClientID: client.ClientID, WebhookURL: client.WebhookURL,
		AllowedOrigins: origins, IsActive: client.IsActive, UserID: client.UserID}
}
