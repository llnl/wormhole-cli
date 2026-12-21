package auth

import (
	"context"
	"fmt"
)

// Kerberos authenticates to the Token Service with the user's Kerberos ticket.
type Kerberos struct {
	// negotiate returns the base64 SPNEGO token for spn. Nil uses spnegoToken, tests stub it.
	negotiate func(ctx context.Context, spn string) (string, error)
}

var _ Method = (*Kerberos)(nil)

// Name returns the method's --auth-method value.
func (k *Kerberos) Name() string { return "kerberos" }

// Token exchanges a Kerberos credential for a new Wormhole token.
func (k *Kerberos) Token(ctx context.Context, req Request) (Result, error) {
	// The Token Service's principal is HTTP/<host>. gokrb5 works out its realm
	// from krb5.conf ([domain_realm], else the realm of the user's ticket).
	spn := "HTTP/" + req.Service.Hostname()

	negotiate := k.negotiate
	if negotiate == nil {
		negotiate = k.spnegoToken
	}

	krbToken, err := negotiate(ctx, spn)
	if err != nil {
		return Result{}, fmt.Errorf("kerberos: %w", err)
	}

	token, err := req.Service.CreateKerberosToken(ctx, req.TokenName, krbToken)
	if err != nil {
		return Result{}, err
	}

	return Result{Token: token}, nil
}
