package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/jcmturner/gokrb5/v8/krberror"
	"github.com/stretchr/testify/assert"

	"github.com/llnl/wormhole-cli/internal/tokenservice"
)

// fakeNegotiate records the SPN it was asked for and returns a fixed token.
func fakeNegotiate(gotSPN *string) func(context.Context, string) (string, error) {
	return func(_ context.Context, spn string) (string, error) {
		*gotSPN = spn

		return "c3BuZWdv", nil
	}
}

// testService returns a Token Service client for a test server that runs handler.
func testService(t *testing.T, handler http.HandlerFunc) *tokenservice.Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c, err := tokenservice.NewClient(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestKerberos_Token(t *testing.T) {
	ctx := context.Background()

	t.Run("asks for HTTP/<host> and sends that SPNEGO token", func(t *testing.T) {
		svc := testService(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Negotiate c3BuZWdv", r.Header.Get("Authorization"))
			assert.Equal(t, "wh-test", r.FormValue("name"))
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`"the-token"`))
		})

		var spn string
		k := &Kerberos{negotiate: fakeNegotiate(&spn)}

		res, err := k.Token(ctx, Request{Service: svc, TokenName: "wh-test"})
		assert.NoError(t, err)
		assert.Equal(t, Result{Token: "the-token"}, res)
		assert.Equal(t, "HTTP/127.0.0.1", spn)
	})

	t.Run("token service errors pass through", func(t *testing.T) {
		svc := testService(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		})

		var spn string
		k := &Kerberos{negotiate: fakeNegotiate(&spn)}

		_, err := k.Token(ctx, Request{Service: svc})
		assert.ErrorIs(t, err, tokenservice.ErrRejected)
	})

	t.Run("credential failure stops before any request", func(t *testing.T) {
		called := false
		svc := testService(t, func(_ http.ResponseWriter, _ *http.Request) {
			called = true
		})

		k := &Kerberos{negotiate: func(context.Context, string) (string, error) {
			return "", ErrNoCredentials
		}}

		_, err := k.Token(ctx, Request{Service: svc})
		assert.ErrorIs(t, err, ErrNoCredentials)
		assert.False(t, called)
	})

	t.Run("default path reads the ticket cache", func(t *testing.T) {
		t.Setenv("KRB5_CONFIG", writeKrb5Conf(t))
		t.Setenv("KRB5CCNAME", "FILE:"+filepath.Join(t.TempDir(), "krb5cc"))

		svc, err := tokenservice.NewClient("https://tokens.example.com", nil)
		if err != nil {
			t.Fatal(err)
		}

		_, err = (&Kerberos{}).Token(ctx, Request{Service: svc})
		assert.ErrorIs(t, err, ErrNoCredentials)
	})
}

// writeKrb5Conf writes a minimal krb5.conf and returns its path.
func writeKrb5Conf(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "krb5.conf")
	conf := `[libdefaults]
  default_realm = WORMHOLE.TEST

[realms]
  WORMHOLE.TEST = {
    kdc = localhost:8088
  }

[domain_realm]
  .example.com = EXAMPLE.COM
`
	if err := os.WriteFile(path, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestEnvFileCCache(t *testing.T) {
	cases := []struct {
		env, want, wantErr string
	}{
		{"FILE:/tmp/cc", "/tmp/cc", ""},
		{"/tmp/cc", "/tmp/cc", ""},
		{"", fmt.Sprintf("/tmp/krb5cc_%d", os.Getuid()), ""},
		{"KEYRING:persistent:1000", "", "isn't a file"},
		{"KCM:1000", "", "isn't a file"},
		{"API:ABC", "", "isn't a file"},
	}
	for _, c := range cases {
		t.Run(c.env, func(t *testing.T) {
			t.Setenv("KRB5CCNAME", c.env)

			got, err := envFileCCache()
			if c.wantErr != "" {
				assert.ErrorIs(t, err, ErrNoCredentials)
				assert.ErrorContains(t, err, c.wantErr)

				return
			}

			if assert.NoError(t, err) {
				assert.Equal(t, c.want, got)
			}
		})
	}
}

func TestUnreachableKDC(t *testing.T) {
	t.Run("networking error gets a plain message", func(t *testing.T) {
		raw := krberror.Errorf(errors.New("dial tcp 127.0.0.1:1: connect: connection refused"),
			krberror.NetworkingError, "failed to communicate with KDC")
		wrapped := fmt.Errorf("TGS Exchange Error: %w", raw)

		err := unreachableKDC(wrapped, "WORMHOLE.TEST", "/etc/krb5.conf")
		assert.ErrorIs(t, err, ErrKDCUnreachable)
		assert.ErrorContains(t, err, "can't reach a Kerberos KDC for realm WORMHOLE.TEST")
		assert.ErrorContains(t, err, "/etc/krb5.conf")
		assert.NotContains(t, err.Error(), "connection refused", "raw gokrb5 detail left out")
	})

	t.Run("other Kerberos errors are left alone", func(t *testing.T) {
		raw := krberror.Errorf(errors.New("x"), krberror.KDCError, "principal unknown")
		assert.NoError(t, unreachableKDC(raw, "R", "/etc/krb5.conf"))
	})

	t.Run("non-Kerberos errors are left alone", func(t *testing.T) {
		assert.NoError(t, unreachableKDC(errors.New("boom"), "R", "/etc/krb5.conf"))
	})
}

func TestKrb5ConfigPath(t *testing.T) {
	t.Run("KRB5_CONFIG, first of a list", func(t *testing.T) {
		t.Setenv("KRB5_CONFIG", "/a.conf:/b.conf")
		assert.Equal(t, "/a.conf", krb5ConfigPath())
	})

	t.Run("default", func(t *testing.T) {
		t.Setenv("KRB5_CONFIG", "")
		assert.Equal(t, defaultKrb5Config, krb5ConfigPath())
	})
}

func TestLoadKrb5Config(t *testing.T) {
	t.Run("reads default realm and domain mapping", func(t *testing.T) {
		cfg, err := loadKrb5Config(writeKrb5Conf(t))
		if assert.NoError(t, err) {
			assert.Equal(t, "WORMHOLE.TEST", cfg.LibDefaults.DefaultRealm)
			assert.Equal(t, "EXAMPLE.COM", cfg.ResolveRealm("tokens.example.com"))
		}
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := loadKrb5Config(filepath.Join(t.TempDir(), "nope.conf"))
		assert.ErrorContains(t, err, "load Kerberos config")
	})
}

func TestSpnegoToken_Errors(t *testing.T) {
	t.Setenv("KRB5_CONFIG", writeKrb5Conf(t))

	t.Run("unreadable ticket cache", func(t *testing.T) {
		t.Setenv("KRB5CCNAME", "FILE:"+filepath.Join(t.TempDir(), "krb5cc"))
		k := &Kerberos{}

		_, err := k.spnegoToken(context.Background(), "HTTP/localhost")
		assert.ErrorIs(t, err, ErrNoCredentials)
		assert.ErrorContains(t, err, "run kinit")
	})

	t.Run("missing KRB5_CONFIG file is named", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "nope.conf")
		t.Setenv("KRB5_CONFIG", missing)

		_, err := (&Kerberos{}).spnegoToken(context.Background(), "HTTP/localhost")
		assert.ErrorContains(t, err, missing)
	})
}
