package auth

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Factory builds a Method from the command's options.
type Factory func(Options) Method

// Default is the method used when none is chosen.
const Default = "kerberos"

// methods maps each --auth-method value to its Factory. To add a method,
// implement Method and add one entry here.
var methods = map[string]Factory{
	"kerberos": func(o Options) Method { return &Kerberos{SPN: o.KrbSPN, Krb5Config: o.Krb5Config} },
}

// New returns the method registered under name.
func New(name string, o Options) (Method, error) {
	f, ok := methods[name]
	if !ok {
		return nil, fmt.Errorf("unknown auth method %q (available: %s)",
			name, strings.Join(Names(), ", "))
	}

	return f(o), nil
}

// Names returns the registered method names, sorted, for help text and errors.
func Names() []string {
	return slices.Sorted(maps.Keys(methods))
}
