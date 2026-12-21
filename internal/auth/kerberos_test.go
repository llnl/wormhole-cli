package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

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
