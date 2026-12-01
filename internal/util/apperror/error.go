package apperror

type Code string

const (
	Validation          Code = "validation_error"
	Authentication      Code = "authentication_error"
	Forbidden           Code = "forbidden"
	NotFound            Code = "not_found"
	Conflict            Code = "conflict"
	IdempotencyMismatch Code = "idempotency_mismatch"
	RequestInProgress   Code = "request_in_progress"
	RateLimited         Code = "rate_limited"
	Unavailable         Code = "service_unavailable"
	Internal            Code = "internal_error"
)

// Error contains a client-safe message and an optional internal cause.
// It does not depend on HTTP or database types.
type Error struct {
	Code    Code
	Message string
	Cause   error
}

func New(code Code, message string) *Error { return &Error{Code: code, Message: message} }
func (e *Error) Error() string             { return e.Message }
func (e *Error) Unwrap() error             { return e.Cause }
