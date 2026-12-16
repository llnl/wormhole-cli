package wh

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/llnl/wormhole-cli/internal/auth"
	"github.com/llnl/wormhole-cli/internal/cmd/wh/args"
	"github.com/llnl/wormhole-cli/internal/logctx"
	"github.com/llnl/wormhole-cli/internal/ns"
	"github.com/llnl/wormhole-cli/internal/routeregistry"
	"github.com/llnl/wormhole-cli/internal/version"
)

// globalHandler is the signature for all command handlers wrapped by globalWrap.
// The a parameter is accepted for uniformity: handlers that need global flag
// values (endpoint, token, verbose) read from a, while handlers that only use
// positional args (community, route) ignore it.
type globalHandler func(ctx context.Context, cCmd *cli.Command, a *args.CLIArgs, registry routeregistry.RegistryService, logger *slog.Logger) error

func Tasks(a *args.CLIArgs, srcs ...cli.MapSource) *cli.Command {
	return &cli.Command{
		Name:    "wh",
		Usage:   "CLI app to create and forward connections through LC Wormhole",
		Version: version.GetVersion(),
		Commands: []*cli.Command{
			openCmd(a, srcs),
			communityCmd(a),
			routeCmd(a),
			getCmd(a, srcs),
		},
	}
}

func openCmd(a *args.CLIArgs, srcs []cli.MapSource) *cli.Command {
	stopOnNthArg := 1
	usage := "Open a new wormhole to proxy from a local app." +
		"\nIf a command is specified, launches the provided command " +
		"in a new network namespace with wormhole forwarding."
	usageText := "wh open [options] [--] [command [options ...]]"

	_, err := ns.Initialize()
	if err != nil {
		usage += "\nNamespacing is not available on this system"
	} else {
		usage += "\nNamespacing is available on this system"
	}

	return &cli.Command{
		Name:         "open",
		Usage:        usage,
		UsageText:    usageText,
		Action:       globalWrap(a, handleOpen),
		Flags:        args.OpenFlags(a, srcs...),
		StopOnNthArg: &stopOnNthArg,
	}
}

func communityCmd(a *args.CLIArgs) *cli.Command {
	usage := "Manage wormhole communities"
	usageText := "wh community [command]"

	return &cli.Command{
		Name:      "community",
		Usage:     usage,
		UsageText: usageText,
		Commands: []*cli.Command{
			communityListCmd(a),
			communityAddCmd(a),
			communityRemoveCmd(a),
			communityAddRouteCmd(a),
			communityRemoveRouteCmd(a),
		},
	}
}

func communityListCmd(a *args.CLIArgs) *cli.Command {
	usage := "List communities or show details for a specific community"
	usageText := "wh community list [community]"

	return &cli.Command{
		Name:      "list",
		Usage:     usage,
		UsageText: usageText,
		Action:    globalWrap(a, listCommunities),
	}
}

func communityAddCmd(a *args.CLIArgs) *cli.Command {
	usage := "Add a new community with the specified name"
	usageText := "wh community add [name]"

	return &cli.Command{
		Name:      "add",
		Usage:     usage,
		UsageText: usageText,
		Action:    globalWrap(a, addCommunity),
	}
}

func communityRemoveCmd(a *args.CLIArgs) *cli.Command {
	usage := "Remove a community by its name or ID (min 8 chars for ID)"
	usageText := "wh community remove [name or id]"

	return &cli.Command{
		Name:      "remove",
		Usage:     usage,
		UsageText: usageText,
		Action:    globalWrap(a, removeCommunity),
	}
}

func communityAddRouteCmd(a *args.CLIArgs) *cli.Command {
	usage := fmt.Sprintf("Add a route to a community. Route can be identified by fqname (domain/name) or ID (min %d chars)", routeregistry.MinIDLength)
	usageText := "wh community add-route [community name or id] [route fqname or id]"

	return &cli.Command{
		Name:      "add-route",
		Usage:     usage,
		UsageText: usageText,
		Action:    globalWrap(a, addRouteToCommunity),
	}
}

func communityRemoveRouteCmd(a *args.CLIArgs) *cli.Command {
	usage := fmt.Sprintf("Remove a route from a community. Route can be identified by fqname (domain/name) or ID (min %d chars)", routeregistry.MinIDLength)
	usageText := "wh community remove-route [community name or id] [route fqname or id]"

	return &cli.Command{
		Name:      "remove-route",
		Usage:     usage,
		UsageText: usageText,
		Action:    globalWrap(a, removeRouteFromCommunity),
	}
}

func routeCmd(a *args.CLIArgs) *cli.Command {
	usage := "Manage wormhole routes"
	usageText := "wh route [command]"

	return &cli.Command{
		Name:      "route",
		Usage:     usage,
		UsageText: usageText,
		Commands: []*cli.Command{
			routeListCmd(a),
		},
	}
}

func routeListCmd(a *args.CLIArgs) *cli.Command {
	usage := "List routes or show details for a specific route"
	usageText := "wh route list [route]"

	return &cli.Command{
		Name:      "list",
		Usage:     usage,
		UsageText: usageText,
		Action:    globalWrap(a, listRoutes),
	}
}

func getCmd(a *args.CLIArgs, srcs []cli.MapSource) *cli.Command {
	usage := "Get resources from Wormhole services"
	usageText := "wh get [command]"

	return &cli.Command{
		Name:      "get",
		Usage:     usage,
		UsageText: usageText,
		Commands: []*cli.Command{
			getTokenCmd(a, srcs),
		},
	}
}

func getTokenCmd(a *args.CLIArgs, srcs []cli.MapSource) *cli.Command {
	usage := "Authenticate to the token service and print a new Wormhole token"
	usageText := "wh get token [options]"

	return &cli.Command{
		Name:      "token",
		Usage:     usage,
		UsageText: usageText,
		Flags:     args.GetTokenFlags(a, srcs...),
		// urfave/cli prints help to stdout on a bad flag, which
		// `$(wh get token)` would capture. Report the error only.
		OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
			return fmt.Errorf("%w (see 'wh get token --help')", err)
		},
		// Not globalWrap: it requires the route registry endpoint and token,
		// which this command doesn't use.
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return handleGetToken(ctx, a, auth.New, cmd.IsSet("output"), os.Stdout, os.Stderr)
		},
	}
}

// handle global flags before executing handler.
func globalWrap(a *args.CLIArgs, handler globalHandler) cli.ActionFunc {
	return func(ctx context.Context, cCmd *cli.Command) error {
		if err := a.Global.CheckRequired(); err != nil {
			return usageError(ctx, cCmd, err)
		}

		verbose := a.Global.Verbose

		cl := logctx.GetLogger(ctx)
		if verbose {
			_ = cl.SetLogLevel(slog.LevelInfo)
		}

		token := a.Global.Token
		endpoint := a.Global.Endpoint
		logger := logctx.Logger(ctx)
		client := &http.Client{
			Timeout: 5 * time.Second,
		}

		registry := routeregistry.NewRegistryClient(token, endpoint, client, logger)

		return handler(ctx, cCmd, a, registry, logger)
	}
}

// usageError prints what urfave/cli prints for a missing Required flag:
// "Incorrect Usage: ..." on stderr, then the command's help on stdout.
func usageError(ctx context.Context, cCmd *cli.Command, err error) error {
	_, _ = fmt.Fprintf(cCmd.Root().ErrWriter, "Incorrect Usage: %s\n\n", err)

	if lineage := cCmd.Lineage(); len(lineage) > 1 {
		_ = cli.ShowCommandHelp(ctx, lineage[1], cCmd.Name)
	}

	return err
}
