package wh

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/llnl/wormhole-cli/internal/auth"
	"github.com/llnl/wormhole-cli/internal/cmd/wh/args"
	"github.com/llnl/wormhole-cli/internal/tokenservice"
	"github.com/llnl/wormhole-cli/internal/userdir"
)

// newMethodFunc builds an auth method by name. Tests replace auth.New.
type newMethodFunc func(name string) (auth.Method, error)

// handleGetToken writes only the token (or one JSON object) to stdout, and
// nothing at all when it fails, so `$(wh get token)` never captures junk.
// With --save it writes the token file instead, and prints to stdout only if
// --output was given (outputSet).
func handleGetToken(ctx context.Context, a *args.CLIArgs, newMethod newMethodFunc,
	outputSet bool, stdout, stderr io.Writer,
) error {
	g := a.GetToken

	// Fail before minting a token we couldn't store.
	if g.Save {
		if _, err := userdir.Ensure(); err != nil {
			return fmt.Errorf("--save: %w", err)
		}
	}

	m, err := newMethod(g.AuthMethod)
	if err != nil {
		return err
	}

	name := g.TokenName
	if name == "" {
		name = defaultTokenName(time.Now())
	}

	service, err := tokenservice.NewClient(g.TokenEndpoint, &http.Client{Timeout: 30 * time.Second})
	if err != nil {
		return err
	}

	res, err := m.Token(ctx, auth.Request{Service: service, TokenName: name})
	if err != nil {
		return explainTokenError(m.Name(), g.TokenEndpoint, name, err)
	}

	if g.Save {
		if err := saveToken(name, res.Token, stderr); err != nil {
			return err
		}

		if !outputSet {
			return nil
		}
	}

	if f, ok := stdout.(*os.File); ok && isTerminal(f) {
		_, _ = fmt.Fprintln(stderr, "warning: this token is a long-lived credential; "+
			"don't paste it into commands, chats or shared files")
	}

	if g.Output == args.OutputJSON {
		return json.NewEncoder(stdout).Encode(tokenOutput{
			Token:         res.Token,
			Name:          name,
			AuthMethod:    m.Name(),
			TokenEndpoint: g.TokenEndpoint,
			IssuedAt:      time.Now().UTC().Format(time.RFC3339),
		})
	}

	_, err = fmt.Fprintln(stdout, res.Token)

	return err
}

// saveToken writes the token to ~/.config/wormhole/token, readable only by
// the user, replacing any token saved earlier.
func saveToken(name, token string, stderr io.Writer) error {
	path, err := userdir.WriteSecret(userdir.TokenFile, []byte(token+"\n"))
	if err != nil {
		// The token exists on the server now; name it so it can be deleted.
		return fmt.Errorf("token %q was created but not saved: %w", name, err)
	}

	_, _ = fmt.Fprintf(stderr, "saved token %q to %s\n", name, path)

	return nil
}

type tokenOutput struct {
	Token         string `json:"token"`
	Name          string `json:"name"`
	AuthMethod    string `json:"auth_method"`
	TokenEndpoint string `json:"token_endpoint"`
	IssuedAt      string `json:"issued_at"`
}

// explainTokenError turns the Token Service errors into messages that
// say what to do next.
func explainTokenError(method, endpoint, name string, err error) error {
	switch {
	case errors.Is(err, tokenservice.ErrNotEnabled):
		return fmt.Errorf("%s login isn't enabled on %s", method, endpoint)
	case errors.Is(err, tokenservice.ErrRejected):
		return fmt.Errorf("%s rejected your %s credentials "+
			"(unknown user, realm not allowed, or bad ticket)", endpoint, method)
	case errors.Is(err, tokenservice.ErrUnavailable):
		return fmt.Errorf("%s login is unavailable on %s right now; this is a token service "+
			"problem, not your credentials", method, endpoint)
	case errors.Is(err, tokenservice.ErrNameTaken):
		return fmt.Errorf("you already have a token named %q; choose another with --token-name", name)
	default:
		return err
	}
}

// defaultTokenName returns wh-<short host>-<UTC timestamp>-<4 hex>. The
// host and time say where a token came from when revoking it later. The
// random suffix stops two runs in the same second clashing (409).
func defaultTokenName(now time.Time) string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}

	host, _, _ = strings.Cut(host, ".")

	suffix := make([]byte, 2)
	_, _ = rand.Read(suffix) // crypto/rand.Read never fails on supported platforms

	return fmt.Sprintf("wh-%s-%s-%x", strings.ToLower(host), now.UTC().Format("20060102150405"), suffix)
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()

	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
