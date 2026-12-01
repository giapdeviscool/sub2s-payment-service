package portal

// PortalSession contains the customer portal URL returned by Paddle.
// It is not a locally persisted checkout or authentication session.
type PortalSession struct {
	PortalURL string `json:"portalUrl"`
}
