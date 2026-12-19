package auth

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Factory builds a Method.
type Factory func() Method

// Default is the method used when none is chosen.
const Default = "kerberos"

// methods maps each --auth-method value to its Factory. To add a method,
// implement Method and add one entry here.
var methods = map[string]Factory{
	"kerberos": func() Method { return &Kerberos{} },
}

// New returns the method registered under name.
func New(name string) (Method, error) {
	f, ok := methods[name]
	if !ok {
		return nil, fmt.Errorf("unknown auth method %q (available: %s)",
			name, strings.Join(Names(), ", "))
	}

	return f(), nil
}

// Names returns the registered method names, sorted, for help text and errors.
func Names() []string {
	return slices.Sorted(maps.Keys(methods))
}
