package auth

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNew(t *testing.T) {
	t.Run("default is registered", func(t *testing.T) {
		assert.Contains(t, Names(), Default)
	})

	t.Run("every name builds a method with that name", func(t *testing.T) {
		for _, name := range Names() {
			m, err := New(name, Options{})
			if assert.NoError(t, err) {
				assert.Equal(t, name, m.Name())
			}
		}
	})

	t.Run("kerberos gets its options", func(t *testing.T) {
		m, err := New("kerberos", Options{KrbSPN: "HTTP/tokens.example.com"})
		if assert.NoError(t, err) {
			assert.Equal(t, "HTTP/tokens.example.com", m.(*Kerberos).SPN)
		}
	})

	t.Run("unknown name lists the valid ones", func(t *testing.T) {
		_, err := New("carrier-pigeon", Options{})
		assert.ErrorContains(t, err, `"carrier-pigeon"`)
		assert.ErrorContains(t, err, "kerberos")
	})
}

// stubMethod is a Method with a fixed name, for registry tests.
type stubMethod struct{ name string }

func (s stubMethod) Name() string { return s.name }

func (stubMethod) Token(context.Context, Request) (Result, error) { return Result{}, nil }

// withMethod registers f under name for the duration of the test.
func withMethod(t *testing.T, name string, f Factory) {
	t.Helper()

	old, had := methods[name]
	methods[name] = f

	t.Cleanup(func() {
		if had {
			methods[name] = old
		} else {
			delete(methods, name)
		}
	})
}

func TestRegistry(t *testing.T) {
	t.Run("a registered method is found and listed in order", func(t *testing.T) {
		withMethod(t, "device", func(Options) Method { return stubMethod{"device"} })

		m, err := New("device", Options{})
		if assert.NoError(t, err) {
			assert.Equal(t, "device", m.Name())
		}
		assert.Equal(t, []string{"device", "kerberos"}, Names())
	})

	t.Run("cleanup removes it again", func(t *testing.T) {
		assert.Equal(t, []string{"kerberos"}, Names())
	})
}
