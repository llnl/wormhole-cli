// Package tokenservice is the client for the Wormhole Token Service's HTTP API.
package tokenservice

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Client calls one Token Service.
type Client struct {
	base *url.URL
	http *http.Client
}

// NewClient returns a client for the Token Service at endpoint. A nil
// httpClient means http.DefaultClient.
func NewClient(endpoint string, httpClient *http.Client) (*Client, error) {
	base, err := parseEndpoint(endpoint)
	if err != nil {
		return nil, err
	}

	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return &Client{base: base, http: httpClient}, nil
}

// Hostname returns the Token Service's host name, without the port.
func (c *Client) Hostname() string { return c.base.Hostname() }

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
