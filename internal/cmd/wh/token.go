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

	"github.com/urfave/cli/v3"

	"github.com/llnl/wormhole-cli/internal/auth"
	"github.com/llnl/wormhole-cli/internal/cmd/wh/args"
)

// newMethodFunc builds an auth method by name; tests replace auth.New.
type newMethodFunc func(name string, o auth.Options) (auth.Method, error)

func getCmd(a *args.CLIArgs, srcs []cli.MapSource) *cli.Command {
	return &cli.Command{
		Name:      "get",
		Usage:     "Get resources from Wormhole services",
		UsageText: "wh get [command]",
		Commands: []*cli.Command{
			{
				Name:      "token",
				Usage:     "Authenticate to the token service and print a new Wormhole token",
				UsageText: "wh get token [options]",
				Flags:     args.GetTokenFlags(a, srcs...),
				// urfave/cli prints help to stdout on a bad flag, which
				// `$(wh get token)` would capture. Report the error only.
				OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
					return fmt.Errorf("%w (see 'wh get token --help')", err)
				},
				Action: func(ctx context.Context, _ *cli.Command) error {
					return handleGetToken(ctx, a, auth.New, os.Stdout, os.Stderr)
				},
			},
		},
	}
}

// handleGetToken writes only the token (or one JSON object) to stdout, and
// nothing at all when it fails, so `$(wh get token)` never captures junk.
func handleGetToken(ctx context.Context, a *args.CLIArgs, newMethod newMethodFunc, stdout, stderr io.Writer) error {
	g := a.GetToken

	m, err := newMethod(g.AuthMethod, auth.Options{KrbSPN: g.KrbSPN, Krb5Config: g.Krb5Config})
	if err != nil {
		return err
	}

	name := g.TokenName
	if name == "" {
		name = defaultTokenName(time.Now())
	}

	res, err := m.Token(ctx, auth.Request{
		Endpoint:  g.TokenEndpoint,
		TokenName: name,
		Client:    &http.Client{Timeout: 30 * time.Second},
	})
	if err != nil {
		return explainTokenError(m.Name(), g.TokenEndpoint, name, err)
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

type tokenOutput struct {
	Token         string `json:"token"`
	Name          string `json:"name"`
	AuthMethod    string `json:"auth_method"`
	TokenEndpoint string `json:"token_endpoint"`
	IssuedAt      string `json:"issued_at"`
}

// explainTokenError turns the auth package's shared errors into messages that
// say what to do next.
func explainTokenError(method, endpoint, name string, err error) error {
	switch {
	case errors.Is(err, auth.ErrNotEnabled):
		return fmt.Errorf("%s login isn't enabled on %s", method, endpoint)
	case errors.Is(err, auth.ErrRejected):
		return fmt.Errorf("%s rejected your %s credentials "+
			"(unknown user, realm not allowed, or bad ticket)", endpoint, method)
	case errors.Is(err, auth.ErrUnavailable):
		return fmt.Errorf("%s login is unavailable on %s right now; this is a token service "+
			"problem, not your credentials", method, endpoint)
	case errors.Is(err, auth.ErrNameTaken):
		return fmt.Errorf("you already have a token named %q; choose another with --token-name", name)
	default:
		return err
	}
}

// defaultTokenName returns wh-<short host>-<UTC timestamp>-<4 hex>. The
// host and time say where a token came from when revoking it later; the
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
