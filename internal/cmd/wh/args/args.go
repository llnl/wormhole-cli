package args

import (
	"fmt"
	"strings"

	"github.com/llnl/wormhole-cli/internal/selfheal"
	"github.com/llnl/wormhole-cli/internal/userdir"
	"github.com/urfave/cli/v3"
)

const (
	DefaultAllowedGroups         = ""
	DefaultAllowedUsers          = ""
	DefaultAppPort               = "8080"
	DefaultAuthBearerHeader      = false
	DefaultCommunity             = ""
	DefaultEndpoint              = ""
	DefaultForbiddenGroups       = ""
	DefaultForbiddenUsers        = ""
	DefaultForwardedHeaderUser   = "X-Forwarded-User"
	DefaultForwardedHeaderGroups = "X-Forwarded-Groups"
	DefaultName                  = ""
	DefaultPodmanCompat          = false
	DefaultToken                 = ""
)

const (
	envPrefix = "WORMHOLE_"

	categoryGeneral = "General"
	categoryTunnel  = "Tunnel"

	// ConfigTableName is the TOML table name used for CLI configuration
	// keys. It is exported so test helpers can generate matching TOML.
	ConfigTableName = "defaults"
)

const (
	endpointName = "endpoint"
	tokenName    = "token"
	verboseName  = "verbose"
)

// CLIArgs is the superset of all CLI configuration. It composes
// GlobalArgs (root-level flags), OpenArgs (open subcommand flags) and
// GetTokenArgs (get token subcommand flags).
type CLIArgs struct {
	Global   GlobalArgs
	Open     OpenArgs
	GetToken GetTokenArgs
	SelfHeal selfheal.Config
}

// GlobalArgs holds values for flags defined on the root command.
// It does NOT include Config or NoDefaults — those are bootstrap-only
// local variables, consumed early and never exposed as flags to the
// actual application.
type GlobalArgs struct {
	Endpoint string
	Token    string
	Verbose  bool
}

// CheckRequired reports the global flags missing for commands that talk to
// the route registry. They aren't marked Required on the root command because
// that would also block commands that don't use them, such as "get token".
func (g GlobalArgs) CheckRequired() error {
	var missing []string
	if g.Endpoint == "" {
		missing = append(missing, endpointName)
	}

	if g.Token == "" {
		missing = append(missing, tokenName)
	}

	switch len(missing) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("required flag %q not set", missing[0])
	default:
		return fmt.Errorf("required flags %q not set", strings.Join(missing, ", "))
	}
}

// tokenSources is the usual env and TOML chain for --token, with the token
// file saved by `wh get token --save` as the last resort.
func tokenSources(srcs ...cli.MapSource) cli.ValueSourceChain {
	chain := flagSources(tokenName, srcs...)
	if path, err := userdir.Path(userdir.TokenFile); err == nil {
		chain.Chain = append(chain.Chain, cli.File(path))
	}

	return chain
}

// GlobalFlags returns the []cli.Flag for the root command (pass 2).
// The srcs parameter provides TOML MapSources for the Sources chain.
// --config and --nodefaults are NOT included here; they are handled
// by the bootstrap command in pass 1.
func GlobalFlags(a *CLIArgs, srcs ...cli.MapSource) []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Category:    categoryGeneral,
			Destination: &a.Global.Endpoint,
			Name:        endpointName,
			Usage:       "Route registry endpoint URL",
			Sources:     flagSources(endpointName, srcs...),
			Value:       DefaultEndpoint,
			Config:      cli.StringConfig{TrimSpace: true},
		},
		&cli.StringFlag{
			Category:    categoryGeneral,
			Destination: &a.Global.Token,
			Name:        tokenName,
			Usage:       "Authentication token (falls back to ~/.config/wormhole/token, written by `wh get token --save`)",
			Sources:     tokenSources(srcs...),
			Value:       DefaultToken,
			Config:      cli.StringConfig{TrimSpace: true},
		},
		&cli.BoolFlag{
			Category:    categoryGeneral,
			Destination: &a.Global.Verbose,
			Name:        verboseName,
			Usage:       "Enable verbose logging",
			Sources:     flagSources(verboseName, srcs...),
			Value:       false,
		},
	}
}
