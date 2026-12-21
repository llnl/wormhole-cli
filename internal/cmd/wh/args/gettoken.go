package args

import (
	"fmt"
	"slices"
	"strings"

	"github.com/llnl/wormhole-cli/internal/auth"
	"github.com/urfave/cli/v3"
)

const (
	DefaultAuthMethod    = auth.Default
	DefaultOutput        = OutputText
	DefaultTokenEndpoint = ""

	OutputText = "text"
	OutputJSON = "json"
)

const (
	tokenEndpointName = "token-endpoint"
	authMethodName    = "auth-method"
	// Not "name": that's open's route name and shares the TOML [defaults] table.
	tokenNameName = "token-name"
	outputName    = "output"
	saveName      = "save"
	// Config key and env var for --save (WORMHOLE_SAVE_TOKEN): "save" alone is
	// too generic for the shared [defaults] table, and `wh open` may reuse it.
	saveConfigKey = "save-token"

	categoryToken = "Token"
)

// GetTokenArgs holds values for flags defined on the "get token" subcommand.
type GetTokenArgs struct {
	TokenEndpoint string
	AuthMethod    string
	TokenName     string
	Output        string
	Save          bool
}

// GetTokenFlags returns the []cli.Flag for the "get token" subcommand.
// The srcs parameter provides TOML MapSources for the Sources chain.
func GetTokenFlags(a *CLIArgs, srcs ...cli.MapSource) []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Category:    categoryToken,
			Destination: &a.GetToken.TokenEndpoint,
			Name:        tokenEndpointName,
			Usage:       "Token service endpoint URL",
			Sources:     flagSources(tokenEndpointName, srcs...),
			Value:       DefaultTokenEndpoint,
			Config:      cli.StringConfig{TrimSpace: true},
		},
		&cli.StringFlag{
			Category:    categoryToken,
			Destination: &a.GetToken.AuthMethod,
			Name:        authMethodName,
			Usage:       "How to authenticate (" + strings.Join(auth.Names(), ", ") + ")",
			Sources:     flagSources(authMethodName, srcs...),
			Value:       DefaultAuthMethod,
			Validator: func(m string) error {
				if !slices.Contains(auth.Names(), m) {
					return fmt.Errorf("unknown auth method %q (available: %s)",
						m, strings.Join(auth.Names(), ", "))
				}

				return nil
			},
		},
		&cli.StringFlag{
			Category:    categoryToken,
			Destination: &a.GetToken.TokenName,
			Name:        tokenNameName,
			Usage:       "Name for the new token (default: wh-<host>-<UTC timestamp>-<4 hex>)",
			Sources:     flagSources(tokenNameName, srcs...),
			Config:      cli.StringConfig{TrimSpace: true},
		},
		&cli.StringFlag{
			Category:    categoryToken,
			Destination: &a.GetToken.Output,
			Name:        outputName,
			Usage:       "Output format (text, json)",
			Sources:     flagSources(outputName, srcs...),
			Value:       DefaultOutput,
			Validator: func(o string) error {
				if o != OutputText && o != OutputJSON {
					return fmt.Errorf("output must be %q or %q", OutputText, OutputJSON)
				}

				return nil
			},
		},
		&cli.BoolFlag{
			Category:    categoryToken,
			Destination: &a.GetToken.Save,
			Name:        saveName,
			Usage:       "Save the token to ~/.config/wormhole/token (readable only by you) instead of printing it",
			Sources:     flagSources(saveConfigKey, srcs...),
		},
	}
}
