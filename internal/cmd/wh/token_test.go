package wh

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/llnl/wormhole-cli/internal/auth"
	"github.com/llnl/wormhole-cli/internal/cmd/wh/args"
	"github.com/llnl/wormhole-cli/internal/tokenservice"
)

// fakeMethod is an auth.Method that returns a fixed result or error.
type fakeMethod struct {
	res    auth.Result
	err    error
	gotReq auth.Request
}

func (f *fakeMethod) Name() string { return "fake" }

func (f *fakeMethod) Token(_ context.Context, req auth.Request) (auth.Result, error) {
	f.gotReq = req

	return f.res, f.err
}

func newFake(m *fakeMethod) newMethodFunc {
	return func(string) (auth.Method, error) { return m, nil }
}

func getTokenArgs(g args.GetTokenArgs) *args.CLIArgs {
	if g.Output == "" {
		g.Output = args.OutputText
	}

	return &args.CLIArgs{GetToken: g}
}

func TestHandleGetToken(t *testing.T) {
	ctx := context.Background()

	t.Run("text: only the token on stdout", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		m := &fakeMethod{res: auth.Result{Token: "the-token"}}
		a := getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts", TokenName: "n"})

		assert.NoError(t, handleGetToken(ctx, a, newFake(m), false, &stdout, &stderr))
		assert.Equal(t, "the-token\n", stdout.String())
		assert.Equal(t, "ts", m.gotReq.Service.Hostname())
		assert.Equal(t, "n", m.gotReq.TokenName)
	})

	t.Run("json: one object", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		m := &fakeMethod{res: auth.Result{Token: "the-token"}}
		a := getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts", TokenName: "n", Output: args.OutputJSON})

		assert.NoError(t, handleGetToken(ctx, a, newFake(m), false, &stdout, &stderr))

		var out tokenOutput
		if !assert.NoError(t, json.Unmarshal(stdout.Bytes(), &out)) {
			return
		}
		assert.Equal(t, "the-token", out.Token)
		assert.Equal(t, "n", out.Name)
		assert.Equal(t, "fake", out.AuthMethod)
		assert.Equal(t, "https://ts", out.TokenEndpoint)
		assert.NotEmpty(t, out.IssuedAt)
	})

	t.Run("default token name", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		m := &fakeMethod{res: auth.Result{Token: "t"}}

		assert.NoError(t, handleGetToken(ctx, getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts"}), newFake(m), false, &stdout, &stderr))
		assert.Regexp(t, `^wh-.+-\d{14}-[0-9a-f]{4}$`, m.gotReq.TokenName)
	})

	failures := []struct {
		name    string
		err     error
		wantMsg string
	}{
		{"not enabled", fmt.Errorf("kerberos: %w", tokenservice.ErrNotEnabled), "isn't enabled on https://ts"},
		{"rejected", fmt.Errorf("kerberos: %w", tokenservice.ErrRejected), "rejected your fake credentials"},
		{"name taken", tokenservice.ErrNameTaken, "--token-name"},
		{"unavailable", fmt.Errorf("kerberos: %w", tokenservice.ErrUnavailable), "not your credentials"},
		{"other", errors.New("boom"), "boom"},
	}
	for _, f := range failures {
		t.Run("failure "+f.name+": nothing on stdout", func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			m := &fakeMethod{err: f.err}
			a := getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts", TokenName: "n"})

			err := handleGetToken(ctx, a, newFake(m), false, &stdout, &stderr)
			assert.ErrorContains(t, err, f.wantMsg)
			assert.Empty(t, stdout.String())
		})
	}

	t.Run("unknown method: nothing on stdout", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		a := getTokenArgs(args.GetTokenArgs{AuthMethod: "nope"})

		assert.Error(t, handleGetToken(ctx, a, auth.New, false, &stdout, &stderr))
		assert.Empty(t, stdout.String())
	})

	t.Run("save writes the token file and nothing to stdout", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		var stdout, stderr bytes.Buffer
		m := &fakeMethod{res: auth.Result{Token: "saved-token"}}

		err := handleGetToken(ctx, getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts", Save: true}), newFake(m), false, &stdout, &stderr)
		if !assert.NoError(t, err) {
			return
		}

		path := filepath.Join(home, ".config", "wormhole", "token")
		data, _ := os.ReadFile(path)
		assert.Equal(t, "saved-token\n", string(data))
		assert.Empty(t, stdout.String())
		assert.Contains(t, stderr.String(), path)
		assert.NotContains(t, stderr.String(), "saved-token")
	})

	t.Run("save with --output also prints", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		var stdout, stderr bytes.Buffer
		m := &fakeMethod{res: auth.Result{Token: "saved-token"}}

		err := handleGetToken(ctx, getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts", Save: true}), newFake(m), true, &stdout, &stderr)
		assert.NoError(t, err)
		assert.Equal(t, "saved-token\n", stdout.String())
	})

	t.Run("save fails before minting when the directory is unsafe", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		dir := filepath.Join(home, ".config", "wormhole")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.Chmod(dir, 0o777); err != nil { //nolint:gosec // the point of the test
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		m := &fakeMethod{res: auth.Result{Token: "t"}}

		err := handleGetToken(ctx, getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts", Save: true}), newFake(m), false, &stdout, &stderr)
		assert.ErrorContains(t, err, "writable by other users")
		assert.Empty(t, m.gotReq.TokenName, "method must not be called")
		assert.Empty(t, stdout.String())
	})

	t.Run("token never appears on stderr", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		m := &fakeMethod{res: auth.Result{Token: "secret-token-value"}}

		assert.NoError(t, handleGetToken(ctx, getTokenArgs(args.GetTokenArgs{TokenEndpoint: "https://ts"}), newFake(m), false, &stdout, &stderr))
		assert.NotContains(t, stderr.String(), "secret-token-value")
	})
}

func TestGetTokenCmd_UsageErrorKeepsStdoutEmpty(t *testing.T) {
	for _, bad := range [][]string{
		{"--output", "yaml"},
		{"--auth-method", "nope"},
		{"--no-such-flag"},
	} {
		t.Run(bad[0], func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			app := Tasks(&args.CLIArgs{})
			app.Writer, app.ErrWriter = &stdout, &stderr

			err := app.Run(context.Background(), append([]string{"wh", "get", "token"}, bad...))
			assert.ErrorContains(t, err, "wh get token --help")
			assert.Empty(t, stdout.String())
		})
	}
}

func TestDefaultTokenName(t *testing.T) {
	now := time.Date(2026, 11, 10, 9, 8, 7, 0, time.UTC)
	name := defaultTokenName(now)

	assert.Regexp(t, regexp.MustCompile(`^wh-[^.]+-20261110090807-[0-9a-f]{4}$`), name)
	assert.Equal(t, name, regexp.MustCompile(`[A-Z]`).ReplaceAllString(name, ""), "lowercase")
}
