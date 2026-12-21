// Package auth gets Wormhole tokens from the Token Service. Each way of
// authenticating is a Method. New looks one up by name in the registry.
package auth

import (
	"context"
	"errors"

	"github.com/llnl/wormhole-cli/internal/tokenservice"
)

// Method is one way of authenticating to the Token Service and getting a
// Wormhole token back.
type Method interface {
	Name() string
	Token(ctx context.Context, req Request) (Result, error)
}

// Request holds what every method needs.
type Request struct {
	Service   *tokenservice.Client
	TokenName string
}

// Result is a newly issued token.
type Result struct {
	Token string
}

// ErrNoCredentials means the user has no credential the method can use.
// Errors from the Token Service itself are in package tokenservice.
var ErrNoCredentials = errors.New("no usable credentials")
