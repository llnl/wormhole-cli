// Package auth gets Wormhole tokens from the Token Service. Each way of
// authenticating is a Method; New looks one up by name in the registry.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Method is one way of authenticating to the Token Service and getting a
// Wormhole token back.
type Method interface {
	Name() string
	Token(ctx context.Context, req Request) (Result, error)
}

// Request holds what every method needs. Method-specific settings live on the
// method's own struct and come from Options.
type Request struct {
	// Endpoint is the Token Service base URL, e.g. https://tokens.example.com.
	Endpoint  string
	TokenName string
	Client    *http.Client
}

// Result is a newly issued token.
type Result struct {
	Token string
}

// Options carries every method-specific setting. Each method reads only the
// fields it needs.
type Options struct {
	KrbSPN     string
	Krb5Config string
}

// Errors shared by every method, so callers can explain a failure without
// knowing which method produced it. Methods wrap these with detail.
var (
	ErrNoCredentials  = errors.New("no usable credentials")
	ErrRejected       = errors.New("token service rejected the credentials")
	ErrNotEnabled     = errors.New("auth method is not enabled on this token service")
	ErrNameTaken      = errors.New("a token with that name already exists")
	ErrUnavailable    = errors.New("auth method is unavailable on this token service")
	ErrKDCUnreachable = errors.New("can't reach a Kerberos KDC")
)

// parseEndpoint checks the Token Service URL. Tokens come back in the response
// body, so plain HTTP is only allowed to the local machine.
func parseEndpoint(endpoint string) (*url.URL, error) {
	if endpoint == "" {
		return nil, errors.New("token service endpoint is not set (--token-endpoint)")
	}

	u, err := url.Parse(strings.TrimRight(endpoint, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid token service endpoint %q", endpoint)
	}

	switch u.Scheme {
	case "https":
	case "http":
		if !isLoopback(u.Hostname()) {
			return nil, fmt.Errorf("refusing plain http to %s: use https", u.Host)
		}
	default:
		return nil, fmt.Errorf("unsupported token service URL scheme %q", u.Scheme)
	}

	return u, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}
