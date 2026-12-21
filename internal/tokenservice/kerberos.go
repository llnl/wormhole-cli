package tokenservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

//nolint:gosec // a URL path, not a credential
const krbTokenPath = "/api/v1/krb/token"

// CreateKerberosToken exchanges a base64 SPNEGO token for a new Wormhole token
// called name.
func (c *Client) CreateKerberosToken(ctx context.Context, name, spnegoToken string) (string, error) {
	form := url.Values{"name": {name}}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.base.String()+krbTokenPath, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}

	// Never log these headers or the response body: both carry credentials.
	req.Header.Set("Authorization", "Negotiate "+spnegoToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		return "", krbStatusError(resp, name)
	}

	// The endpoint returns the token as a bare JSON string.
	var token string
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return "", fmt.Errorf("decode token response: %w", err)
	}

	if token == "" {
		return "", errors.New("token service returned an empty token")
	}

	return token, nil
}

// krbStatusError maps a non-201 response from the Kerberos endpoint to an
// error, using the shared errors where the command has a better message.
func krbStatusError(resp *http.Response, tokenName string) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		// A Negotiate token on a 401 asks for another handshake round. Token
		// Service starts a fresh context per request, so that round could
		// never complete: report it rather than retry.
		if strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Negotiate ") {
			return errors.New("kerberos: the token service asked for another " +
				"handshake round, which it can't complete (a server-side problem)")
		}

		return fmt.Errorf("kerberos: %w", ErrRejected)
	case http.StatusNotFound:
		return fmt.Errorf("kerberos: %w", ErrNotEnabled)
	case http.StatusConflict:
		return fmt.Errorf("%w: %q", ErrNameTaken, tokenName)
	case http.StatusServiceUnavailable:
		// Token Service couldn't load its own keytab/acceptor credential.
		return fmt.Errorf("kerberos: %w", ErrUnavailable)
	default:
		return fmt.Errorf("token service returned HTTP %d", resp.StatusCode)
	}
}
