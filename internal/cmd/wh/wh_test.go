package wh

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/urfave/cli/v3"
	"go.uber.org/mock/gomock"

	"github.com/llnl/wormhole-cli/internal/cmd/wh/args"
	"github.com/llnl/wormhole-cli/internal/logctx"
	"github.com/llnl/wormhole-cli/internal/routeregistry"
	"github.com/llnl/wormhole-cli/test/mocks/mock_routeregistry"
)

func TestTasks_Structure(t *testing.T) {
	a := &args.CLIArgs{}
	app := Tasks(a)

	t.Run("app name", func(t *testing.T) {
		assert.Equal(t, "wh", app.Name)
	})

	t.Run("subcommands", func(t *testing.T) {
		names := make(map[string]bool)
		for _, cmd := range app.Commands {
			names[cmd.Name] = true
		}
		assert.True(t, names["open"])
		assert.True(t, names["community"])
		assert.True(t, names["route"])
		assert.True(t, names["get"])
	})

	t.Run("open has flags", func(t *testing.T) {
		var openCmd *cli.Command
		for _, cmd := range app.Commands {
			if cmd.Name == "open" {
				openCmd = cmd
				break
			}
		}
		assert.NotNil(t, openCmd)

		names := make(map[string]bool)
		for _, f := range openCmd.Flags {
			for _, n := range f.Names() {
				names[n] = true
			}
		}
		for _, expected := range []string{"name", "community", "app-port", "allowed-users", "allowed-groups", "forbidden-users", "forbidden-groups", "forwarded-header-user", "forwarded-header-groups", "min-retry-backoff", "max-retry-backoff"} {
			assert.True(t, names[expected], "missing open flag %q", expected)
		}
	})

	t.Run("community subcommands", func(t *testing.T) {
		var communityCmd *cli.Command
		for _, cmd := range app.Commands {
			if cmd.Name == "community" {
				communityCmd = cmd
				break
			}
		}
		assert.NotNil(t, communityCmd)

		names := make(map[string]bool)
		for _, cmd := range communityCmd.Commands {
			names[cmd.Name] = true
		}
		assert.True(t, names["list"])
		assert.True(t, names["add"])
		assert.True(t, names["remove"])
		assert.True(t, names["add-route"])
		assert.True(t, names["remove-route"])
	})

	t.Run("route subcommands", func(t *testing.T) {
		var routeCmd *cli.Command
		for _, cmd := range app.Commands {
			if cmd.Name == "route" {
				routeCmd = cmd
				break
			}
		}
		assert.NotNil(t, routeCmd)

		names := make(map[string]bool)
		for _, cmd := range routeCmd.Commands {
			names[cmd.Name] = true
		}
		assert.True(t, names["list"])
	})
}

// newTestCLIArgs returns a CLIArgs pre-populated with test defaults.
func newTestCLIArgs() *args.CLIArgs {
	return &args.CLIArgs{
		Global: args.GlobalArgs{
			Endpoint: "http://test-endpoint",
			Token:    "test-token",
		},
	}
}

// setupWrap returns a pre-configured CLIArgs and context with logger.
// The logger starts at Warn level; set a.Global.Verbose to true to enable Info level.
func setupWrap(t *testing.T) (context.Context, *args.CLIArgs, *logctx.ContextLogger) {
	t.Helper()
	a := newTestCLIArgs()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	levelVar := &slog.LevelVar{}
	levelVar.Set(slog.LevelWarn)
	cl := logctx.New(logger, levelVar)
	ctx := logctx.WithLogger(context.Background(), cl)

	return ctx, a, cl
}

func TestGlobalWrap_BasicBehavior(t *testing.T) {
	t.Run("reads endpoint and token", func(t *testing.T) {
		ctx, a, _ := setupWrap(t)

		wrapped := globalWrap(a, func(ctx context.Context, cCmd *cli.Command, a *args.CLIArgs, registry routeregistry.RegistryService, logger *slog.Logger) error {
			return nil
		})
		cli.ActionFunc(wrapped)(ctx, &cli.Command{})

		assert.Equal(t, "http://test-endpoint", a.Global.Endpoint)
		assert.Equal(t, "test-token", a.Global.Token)
	})

	t.Run("verbose sets info level", func(t *testing.T) {
		ctx, a, cl := setupWrap(t)
		a.Global.Verbose = true

		wrapped := globalWrap(a, func(ctx context.Context, cCmd *cli.Command, a *args.CLIArgs, registry routeregistry.RegistryService, logger *slog.Logger) error {
			return nil
		})
		cli.ActionFunc(wrapped)(ctx, &cli.Command{})

		level, _ := cl.GetLogLevel()
		assert.Equal(t, slog.LevelInfo, *level)
	})

	t.Run("non-verbose keeps warn", func(t *testing.T) {
		ctx, a, cl := setupWrap(t)
		a.Global.Verbose = false

		wrapped := globalWrap(a, func(ctx context.Context, cCmd *cli.Command, a *args.CLIArgs, registry routeregistry.RegistryService, logger *slog.Logger) error {
			return nil
		})
		cli.ActionFunc(wrapped)(ctx, &cli.Command{})

		level, _ := cl.GetLogLevel()
		assert.Equal(t, slog.LevelWarn, *level)
	})
}

func TestGlobalWrap_RegistryClientCreated(t *testing.T) {
	ctx, a, _ := setupWrap(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	a.Global.Endpoint = server.URL

	var registryOK bool
	wrapped := globalWrap(a, func(ctx context.Context, cCmd *cli.Command, a *args.CLIArgs, registry routeregistry.RegistryService, logger *slog.Logger) error {
		registryOK = registry != nil
		return nil
	})
	cli.ActionFunc(wrapped)(ctx, &cli.Command{})
	assert.True(t, registryOK)
}

func TestGlobalWrap_MissingFlagsPrintsUsage(t *testing.T) {
	t.Setenv("WORMHOLE_ENDPOINT", "")
	t.Setenv("WORMHOLE_TOKEN", "")

	a := &args.CLIArgs{}
	app := Tasks(a)
	app.Flags = args.GlobalFlags(a)

	var stdout, stderr bytes.Buffer
	app.Writer, app.ErrWriter = &stdout, &stderr

	err := app.Run(context.Background(), []string{"wh", "route", "list"})

	assert.EqualError(t, err, `required flags "endpoint, token" not set`)
	assert.Equal(t, "Incorrect Usage: required flags \"endpoint, token\" not set\n\n", stderr.String())
	assert.Contains(t, stdout.String(), "wh route list - List routes")
}

func TestParseAccessRules(t *testing.T) {
	t.Run("parses users and groups", func(t *testing.T) {
		allowed, forbidden, err := parseAccessRules(args.OpenArgs{
			AllowedUsers:    "alice,bob,,",
			AllowedGroups:   "developers",
			ForbiddenUsers:  "mallory",
			ForbiddenGroups: "contractors,guests",
		})

		assert.NoError(t, err)
		assert.Equal(t, accessUserGroups{Users: []string{"alice", "bob"}, Groups: []string{"developers"}}, allowed)
		assert.Equal(t, accessUserGroups{Users: []string{"mallory"}, Groups: []string{"contractors", "guests"}}, forbidden)
	})

	t.Run("requires an allowed user or group", func(t *testing.T) {
		_, _, err := parseAccessRules(args.OpenArgs{})

		assert.EqualError(t, err, "cannot create a wormhole with no allowed users and groups")
	})

	t.Run("rejects overlapping users", func(t *testing.T) {
		_, _, err := parseAccessRules(args.OpenArgs{AllowedUsers: "alice,bob", ForbiddenUsers: "bob"})

		assert.EqualError(t, err, `cannot both allow and forbid access for ["bob"]`)
	})

	t.Run("rejects overlapping groups", func(t *testing.T) {
		_, _, err := parseAccessRules(args.OpenArgs{AllowedGroups: "developers,admins", ForbiddenGroups: "admins"})

		assert.EqualError(t, err, `cannot both allow and forbid access for ["admins"]`)
	})
}

func TestAirlockIssuerURL(t *testing.T) {
	_, err := airlockIssuerURL(nil)
	assert.EqualError(t, err, "route registration returned no response")

	_, err = airlockIssuerURL(&routeregistry.RegistrationResponse{})
	assert.EqualError(t, err, "route registration response is missing Airlock JWT issuer URL")

	empty := ""
	_, err = airlockIssuerURL(&routeregistry.RegistrationResponse{Airlock: routeregistry.Airlock{JwtIssuerURL: &empty}})
	assert.EqualError(t, err, "route registration response is missing Airlock JWT issuer URL")
}

func TestOpenWormholeRejectsNilRegistration(t *testing.T) {
	registry := mock_routeregistry.NewMockRegistryService(gomock.NewController(t))
	registry.EXPECT().RegisterRoute(gomock.Any(), "", "").Return(nil, nil)
	a := &args.CLIArgs{Open: args.OpenArgs{AppPort: "8080", AllowedUsers: "test"}}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	err := openWormhole(context.Background(), a, registry, logger, false)

	assert.ErrorContains(t, err, "route registration returned no response")
}
