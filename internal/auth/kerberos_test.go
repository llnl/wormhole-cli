package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// fakeNegotiate records the SPN it was asked for and returns a fixed token.
func fakeNegotiate(gotSPN *string) func(context.Context, string) (string, error) {
	return func(_ context.Context, spn string) (string, error) {
		*gotSPN = spn

		return "c3BuZWdv", nil
	}
}

func TestKerberos_Token(t *testing.T) {
	t.Run("sends a Negotiate form request and decodes the token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, krbTokenPath, r.URL.Path)
			assert.Equal(t, "Negotiate c3BuZWdv", r.Header.Get("Authorization"))
			assert.Equal(t, "wh-test", r.FormValue("name"))
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`"the-token"`))
		}))
		defer srv.Close()

		var spn string
		k := &Kerberos{negotiate: fakeNegotiate(&spn)}

		res, err := k.Token(context.Background(), Request{
			Endpoint: srv.URL, TokenName: "wh-test", Client: srv.Client(),
		})
		assert.NoError(t, err)
		assert.Equal(t, Result{Token: "the-token"}, res)
		assert.Equal(t, "HTTP/127.0.0.1", spn)
	})

	t.Run("explicit SPN wins", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`"t"`))
		}))
		defer srv.Close()

		var spn string
		k := &Kerberos{SPN: "HTTP/tokens.internal.example.com", negotiate: fakeNegotiate(&spn)}

		_, err := k.Token(context.Background(), Request{Endpoint: srv.URL, Client: srv.Client()})
		assert.NoError(t, err)
		assert.Equal(t, "HTTP/tokens.internal.example.com", spn)
	})

	statuses := []struct {
		code int
		want error
	}{
		{http.StatusUnauthorized, ErrRejected},
		{http.StatusNotFound, ErrNotEnabled},
		{http.StatusConflict, ErrNameTaken},
		{http.StatusServiceUnavailable, ErrUnavailable},
	}
	for _, s := range statuses {
		t.Run(http.StatusText(s.code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(s.code)
			}))
			defer srv.Close()

			var spn string
			k := &Kerberos{negotiate: fakeNegotiate(&spn)}

			_, err := k.Token(context.Background(), Request{Endpoint: srv.URL, Client: srv.Client()})
			assert.ErrorIs(t, err, s.want)
		})
	}

	t.Run("401 asking for another round is not 'rejected'", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", "Negotiate b25lbW9yZQ==")
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()

		var spn string
		k := &Kerberos{negotiate: fakeNegotiate(&spn)}

		_, err := k.Token(context.Background(), Request{Endpoint: srv.URL, Client: srv.Client()})
		assert.ErrorContains(t, err, "another handshake round")
		assert.NotErrorIs(t, err, ErrRejected)
	})

	t.Run("plain 401 challenge is rejected", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", "Negotiate")
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()

		var spn string
		k := &Kerberos{negotiate: fakeNegotiate(&spn)}

		_, err := k.Token(context.Background(), Request{Endpoint: srv.URL, Client: srv.Client()})
		assert.ErrorIs(t, err, ErrRejected)
	})

	t.Run("unexpected status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		var spn string
		k := &Kerberos{negotiate: fakeNegotiate(&spn)}

		_, err := k.Token(context.Background(), Request{Endpoint: srv.URL, Client: srv.Client()})
		assert.ErrorContains(t, err, "500")
	})

	t.Run("empty token is an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`""`))
		}))
		defer srv.Close()

		var spn string
		k := &Kerberos{negotiate: fakeNegotiate(&spn)}

		_, err := k.Token(context.Background(), Request{Endpoint: srv.URL, Client: srv.Client()})
		assert.Error(t, err)
	})

	t.Run("credential failure stops before any request", func(t *testing.T) {
		called := false
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
			called = true
		}))
		defer srv.Close()

		k := &Kerberos{negotiate: func(context.Context, string) (string, error) {
			return "", ErrNoCredentials
		}}

		_, err := k.Token(context.Background(), Request{Endpoint: srv.URL, Client: srv.Client()})
		assert.ErrorIs(t, err, ErrNoCredentials)
		assert.False(t, called)
	})

	t.Run("default path reads the ticket cache", func(t *testing.T) {
		t.Setenv("KRB5_CONFIG", writeKrb5Conf(t))
		t.Setenv("KRB5CCNAME", "FILE:"+filepath.Join(t.TempDir(), "krb5cc"))

		_, err := (&Kerberos{}).Token(context.Background(), Request{Endpoint: "https://tokens.example.com"})
		assert.ErrorIs(t, err, ErrNoCredentials)
	})
}
