package tokenservice

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseEndpoint(t *testing.T) {
	ok := []struct{ in, want string }{
		{"https://tokens.example.com", "https://tokens.example.com"},
		{"https://tokens.example.com/", "https://tokens.example.com"},
		{"http://localhost:5002", "http://localhost:5002"},
		{"http://127.0.0.1:5002", "http://127.0.0.1:5002"},
		{"http://[::1]:5002", "http://[::1]:5002"},
	}
	for _, c := range ok {
		t.Run(c.in, func(t *testing.T) {
			u, err := parseEndpoint(c.in)
			if assert.NoError(t, err) {
				assert.Equal(t, c.want, u.String())
			}
		})
	}

	bad := []struct{ in, wantErr string }{
		{"", "not set"},
		{"http://tokens.example.com", "refusing plain http"},
		{"ftp://tokens.example.com", "unsupported"},
		{"tokens.example.com", "invalid"},
	}
	for _, c := range bad {
		t.Run("rejects "+c.in, func(t *testing.T) {
			_, err := parseEndpoint(c.in)
			assert.ErrorContains(t, err, c.wantErr)
		})
	}
}

func TestNewClient(t *testing.T) {
	c, err := NewClient("https://tokens.example.com:8443/", nil)
	if assert.NoError(t, err) {
		assert.Equal(t, "tokens.example.com", c.Hostname())
	}

	_, err = NewClient("http://tokens.example.com", nil)
	assert.ErrorContains(t, err, "refusing plain http")
}
