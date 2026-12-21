package tokenservice

import "errors"

// Token Service responses that callers explain to the user. Endpoint methods
// wrap these with detail.
var (
	ErrRejected    = errors.New("token service rejected the credentials")
	ErrNotEnabled  = errors.New("auth method is not enabled on this token service")
	ErrNameTaken   = errors.New("a token with that name already exists")
	ErrUnavailable = errors.New("auth method is unavailable on this token service")
)
