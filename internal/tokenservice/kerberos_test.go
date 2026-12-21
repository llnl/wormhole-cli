package tokenservice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// newTestClient returns a Client for a test server that runs handler.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	c, err := NewClient(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestCreateKerberosToken(t *testing.T) {
	ctx := context.Background()

	t.Run("sends a Negotiate form request and decodes the token", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, krbTokenPath, r.URL.Path)
			assert.Equal(t, "Negotiate c3BuZWdv", r.Header.Get("Authorization"))
			assert.Equal(t, "wh-test", r.FormValue("name"))
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`"the-token"`))
		})

		token, err := c.CreateKerberosToken(ctx, "wh-test", "c3BuZWdv")
		assert.NoError(t, err)
		assert.Equal(t, "the-token", token)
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
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(s.code)
			})

			_, err := c.CreateKerberosToken(ctx, "n", "tok")
			assert.ErrorIs(t, err, s.want)
		})
	}

	t.Run("401 asking for another round is not 'rejected'", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", "Negotiate b25lbW9yZQ==")
			w.WriteHeader(http.StatusUnauthorized)
		})

		_, err := c.CreateKerberosToken(ctx, "n", "tok")
		assert.ErrorContains(t, err, "another handshake round")
		assert.NotErrorIs(t, err, ErrRejected)
	})

	t.Run("plain 401 challenge is rejected", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", "Negotiate")
			w.WriteHeader(http.StatusUnauthorized)
		})

		_, err := c.CreateKerberosToken(ctx, "n", "tok")
		assert.ErrorIs(t, err, ErrRejected)
	})

	t.Run("unexpected status", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})

		_, err := c.CreateKerberosToken(ctx, "n", "tok")
		assert.ErrorContains(t, err, "500")
	})

	t.Run("empty token is an error", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`""`))
		})

		_, err := c.CreateKerberosToken(ctx, "n", "tok")
		assert.Error(t, err)
	})
}
