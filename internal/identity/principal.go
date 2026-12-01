package identity

type Role string

const (
	Admin     Role = "admin"
	Developer Role = "client"
)

type User struct {
	ID       string
	Username string
	Role     Role
}

func (u User) Valid() bool {
	return u.ID != "" && u.Username != "" && (u.Role == Admin || u.Role == Developer)
}
func (u User) CanManage(ownerID *string) bool {
	return u.Valid() && (u.Role == Admin || (ownerID != nil && *ownerID == u.ID))
}

// Client separates the internal UUID from the public credential sent in headers.
type Client struct{ ID, CredentialID string }
