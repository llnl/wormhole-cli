package auth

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

// Kerberos authenticates with SPNEGO against the Token Service's Kerberos
// endpoint.
type Kerberos struct {
	// SPN is the Token Service's service principal, as HTTP/host with no
	// realm. Empty means HTTP/<host of the endpoint>.
	SPN string

	// Krb5Config is the krb5.conf to use. Empty means KRB5_CONFIG, then
	// /etc/krb5.conf.
	Krb5Config string

	// negotiate returns the base64 SPNEGO token to send for spn. Nil means
	// spnegoToken; tests replace it to avoid needing a KDC.
	negotiate func(ctx context.Context, spn string) (string, error)
}

var _ Method = (*Kerberos)(nil)

// Name returns the method's --auth-method value.
func (k *Kerberos) Name() string { return "kerberos" }

// Token exchanges a Kerberos credential for a new Wormhole token.
func (k *Kerberos) Token(ctx context.Context, req Request) (Result, error) {
	base, err := parseEndpoint(req.Endpoint)
	if err != nil {
		return Result{}, err
	}

	spn := k.SPN
	if spn == "" {
		spn = "HTTP/" + base.Hostname()
	}

	negotiate := k.negotiate
	if negotiate == nil {
		negotiate = k.spnegoToken
	}

	krbToken, err := negotiate(ctx, spn)
	if err != nil {
		return Result{}, fmt.Errorf("kerberos: %w", err)
	}

	form := url.Values{"name": {req.TokenName}}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		base.String()+krbTokenPath, strings.NewReader(form.Encode()))
	if err != nil {
		return Result{}, fmt.Errorf("build token request: %w", err)
	}

	// Never log these headers or the response body: both carry credentials.
	httpReq.Header.Set("Authorization", "Negotiate "+krbToken)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := req.Client.Do(httpReq)
	if err != nil {
		return Result{}, fmt.Errorf("token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		return Result{}, krbStatusError(resp, req.TokenName)
	}

	// The endpoint returns the token as a bare JSON string.
	var token string
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return Result{}, fmt.Errorf("decode token response: %w", err)
	}

	if token == "" {
		return Result{}, errors.New("token service returned an empty token")
	}

	return Result{Token: token}, nil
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
