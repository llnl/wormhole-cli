# `wormhole-cli`

### Command Line Interface for LC Wormhole

`wormhole-cli`, installed for users as `wh`, opens Wormholes from HPC or local
applications to the Wormhole platform.

## Table of Contents

- [Description](#description)
- [How the CLI Fits Into Wormhole](#how-the-cli-fits-into-wormhole)
- [Installation and Deployment](#installation-and-deployment)
- [Configuration](#configuration)
- [Running](#running)
- [Namespacing](#namespacing)
- [Testing](#testing)
- [Developer Notes](#developer-notes)
- [Governance](#governance)

## Description

`wh` is a Go CLI that creates and forwards connections from user applications
into Wormhole. The main `wh open` command registers a route with Route
Registry, starts an embedded Airlock proxy for local request authentication,
and opens a Piko upstream tunnel that forwards approved Wormhole traffic to the
application port. `wh get token` gets a Wormhole token from the Token Service
using Kerberos, so users don't have to fetch one elsewhere. Major dependencies
include Go, the sibling `airlock` module, the Piko client, `urfave/cli/v3`,
`gokrb5`, Zap, and `x/sync/errgroup`.

The code is organized around `main.go`, which wires signal handling, logging,
version printing, and CLI task registration. User-facing commands live in
`internal/cmd/wh`; HTTP request helpers live in `internal/requester`; Route
Registry API types and client behavior live in `internal/routeregistry`; token
auth methods (Kerberos) live in `internal/auth`; the per-user directory
(`~/.config/wormhole`) lives in `internal/userdir`; Linux
namespace support lives in `internal/ns`; and version metadata lives in
`internal/version`. Output is intentionally plain text and table oriented so it
is usable from HPC login shells and scripts.

Within Wormhole, the CLI is the user entry point for launching apps. It hides
the lower-level work of creating Route Registry records, preparing Airlock
authorization metadata, opening the outbound Piko tunnel, and optionally
isolating the launched workload in Linux namespaces. Users get a stable
Wormhole URL without manually configuring SSH tunnels, VNC, Piko, Airlock, or
gateway rules.

## How the CLI Fits Into Wormhole

```mermaid
flowchart LR
    User["User on HPC"]
    CLI["wh open"]
    Registry["Route Registry"]
    Airlock["Embedded Airlock"]
    Piko["Piko upstream tunnel"]
    Gateway["Holepunch / Envoy"]
    App["Local app"]

    User --> CLI
    CLI --> Registry
    CLI --> Airlock
    CLI --> Piko
    Gateway --> Piko
    Piko --> Airlock
    Airlock --> App
```

Before any of this, `wh get token` exchanges the user's Kerberos ticket for a
Wormhole token at the Token Service (`POST /api/v1/krb/token`). Every other
command sends that token to Route Registry.

The tunnel connection is outbound from the compute node. When namespaced mode is
used, the app and Piko agent run in isolated Linux namespaces so other users on
the node cannot directly connect to the app.

## Installation and Deployment

### User Installation

On HPC systems, `wormhole-cli` is expected to be distributed as a user-facing
`wh` binary on the target clusters. Site deployment should place the binary on
the user `PATH` and provide a default config file at:

```text
/etc/wormhole/cli.toml
```

### Build from Source

For local development:

```shell
go build -o wh .
```

The project Makefile writes build artifacts to `binaries/`:

```shell
make build
```

This creates `binaries/wormhole-cli`. Site packaging may rename or symlink this
binary to `wh`.

Build Linux release artifacts:

```shell
make build-linux
```

This creates Linux amd64 and arm64 binaries in `binaries/`.

Spack and direnv support are available through `spack.yaml` and `.envrc`.

## Configuration

`wh` reads configuration from three sources, layered in order of increasing
precedence:

1. **System config** — `/etc/wormhole/cli.toml` (skipped with `--nodefaults`
   or `WORMHOLE_NODEFAULTS=1`)
2. **User config** — one or more TOML files specified with `--config`
   (repeatable; layered in the order given)
3. **CLI flags and environment variables** — highest precedence

`--token` has one more, lowest-precedence source: `~/.config/wormhole/token`,
written by `wh get token --save`.

Config files use a `[defaults]` section with lowercase, hyphenated keys that
match the CLI flag names:

```toml
[defaults]
endpoint = "https://route-registry.example.com"
token    = "abc123"
app-port = 8080
verbose  = true
```

Global options:

```text
--config path        Path to a TOML configuration file (repeatable, layered after system config)
--nodefaults         Skip system config at /etc/wormhole/cli.toml
--endpoint           Optional custom Route Registry endpoint
--token              Required Wormhole authentication token (falls back to ~/.config/wormhole/token)
--verbose            Enable verbose logging
```

Environment variables map to CLI flags:

```text
WORMHOLE_NODEFAULTS    Set to "1" or "true" to skip system config
WORMHOLE_CONFIG        Path to a TOML configuration file (comma-separated for multiple)
WORMHOLE_ENDPOINT
WORMHOLE_TOKEN
WORMHOLE_VERBOSE
WORMHOLE_NAME
WORMHOLE_COMMUNITY
WORMHOLE_APP_PORT
WORMHOLE_ALLOWED_GROUPS
WORMHOLE_ALLOWED_USERS
WORMHOLE_FORBIDDEN_USERS
WORMHOLE_FORBIDDEN_GROUPS
WORMHOLE_FORWARDED_HEADER_USER
WORMHOLE_FORWARDED_HEADER_GROUPS
WORMHOLE_MIN_RETRY_BACKOFF
WORMHOLE_MAX_RETRY_BACKOFF
WORMHOLE_TOKEN_ENDPOINT
WORMHOLE_AUTH_METHOD
WORMHOLE_TOKEN_NAME
WORMHOLE_OUTPUT
WORMHOLE_SAVE
WORMHOLE_KRB_SPN
WORMHOLE_KRB5_CONFIG
```

Precedence: CLI flag > environment variable > user config (last wins for
duplicate keys) > system config > (for `--token` only) the saved token file.
A variable that is exported but empty still counts as set.

`--config` and `--nodefaults` cannot be set from TOML files due to circular
dependency with the config loading logic.

`wh open` retries transient Route Registry failures and Piko reconnections.
Retry backoff defaults to a 100ms minimum and a 15s maximum. Configure these
bounds through `--min-retry-backoff` and `--max-retry-backoff`. The minimum
backoff cannot be configured below 100ms.

## Running

### Get a Token

Usage:

```text
wh get token [options]
```

`wh get token` authenticates to the Token Service and creates a new Wormhole
token. Kerberos is the only method for now. Sites normally set
`token-endpoint` in `/etc/wormhole/cli.toml`; otherwise pass
`--token-endpoint`.

You need a Kerberos ticket in a **file** ticket cache first. `wh` reads
`KRB5CCNAME`, or `/tmp/krb5cc_<uid>` if it's unset. It can't read `KEYRING:`,
`KCM:` or macOS `API:` caches; on those systems, get a ticket into a file:

```shell
export KRB5CCNAME=FILE:/tmp/krb5cc_$(id -u)_wh
kinit
```

Save the token where every other `wh` command will find it:

```shell
wh get token --save
wh route list            # no --token needed
```

Or print it, for use in the current shell or a script:

```shell
export WORMHOLE_TOKEN="$(wh get token)"
wh get token --output json
```

`wh get token` options:

| Option | Purpose |
| --- | --- |
| `--token-endpoint` | Token Service URL. Must be `https`, except for `localhost`. |
| `--auth-method` | How to authenticate. Defaults to `kerberos` (the only method). |
| `--token-name` | Name for the new token. Defaults to `wh-<host>-<UTC timestamp>-<4 hex>`. Names are unique per user. |
| `--output` | `text` (the token only) or `json` (token, name, method, endpoint, time). Defaults to `text`. |
| `--save` | Write the token to `~/.config/wormhole/token` (mode 0600) instead of printing it. Add `--output` to print it too. |
| `--krb-spn` | Token Service principal as `HTTP/host`, without `@REALM`. Defaults to `HTTP/<token-endpoint host>`; only needed when you reach the service by another hostname. |
| `--krb5-config` | Kerberos config file. Defaults to `$KRB5_CONFIG`, then `/etc/krb5.conf`. `include`/`includedir` lines are ignored. |

Only the token (or the JSON object) goes to stdout, so `$(wh get token)` is
safe to capture. On any failure `wh` exits non-zero and writes nothing to
stdout.

The token is a long-lived credential (30 days by default): anyone who has it
can act as you. To keep it safe:

- Prefer `--save` or `WORMHOLE_TOKEN` over `--token "$(wh get token)"`.
  Command-line arguments are visible to other users in `ps`.
- Don't redirect it into a file yourself unless the file is private:
  `(umask 077; wh get token > token.txt)`.
- In CI, mask the value in logs.

Every run creates a new token on the server. Saving again replaces
`~/.config/wormhole/token` but doesn't delete the old token, which stays valid
until it expires. To revoke a token, delete it by name in the Token Service
(`DELETE /api/v1/token?name=<name>`, with your normal web login). The default
names say which host and time a token came from.

### Open a Wormhole

Usage:

```text
wh open [options] [--] [command [options ...]]
```

Open a Wormhole to an already-running app on port 8080:

```shell
wh --token "$WORMHOLE_TOKEN" open \
  --name galactic-vis-app \
  --app-port 8080 \
  --allowed-groups project-a
```

Launch an app in namespaced mode and open a Wormhole to it:

```shell
wh --token "$WORMHOLE_TOKEN" open \
  --name galactic-vis-app \
  --app-port 8080 \
  --allowed-users alice,bob \
  -- python -m http.server 8080
```

`wh open` options:

| Option | Purpose |
| --- | --- |
| `--name` | Wormhole name used for the URL, such as `galactic-vis-app`. Required. Names may not contain underscores. |
| `--community` | Optional app community group for shared authentication. |
| `--app-port` | Local application port to forward. Defaults to `8080`. |
| `--allowed-groups` | Comma-separated groups allowed to access the app. |
| `--allowed-users` | Comma-separated users allowed to access the app. |
| `--forbidden-users` | Comma-separated users explicitly denied access. |
| `--forbidden-groups` | Comma-separated groups explicitly denied access. |
| `--forwarded-header-user` | Header populated with request username. Defaults to `X-Forwarded-User`. |
| `--forwarded-header-groups` | Header populated with request groups. Defaults to `X-Forwarded-Groups`. |
| `--min-retry-backoff` | Minimum delay between tunnel recovery attempts. Defaults to and cannot be less than `100ms`. |
| `--max-retry-backoff` | Maximum delay between tunnel recovery attempts. Defaults to `15s`. |

At least one allowed user or allowed group is required. A user or group cannot
be both allowed and forbidden for the same route.

### Manage Routes

List routes:

```shell
wh --token "$WORMHOLE_TOKEN" route list
```

Show one route by fully qualified name or ID:

```shell
wh --token "$WORMHOLE_TOKEN" route list route_id
```

### Manage Communities

List communities:

```shell
wh --token "$WORMHOLE_TOKEN" community list
```

Show one community:

```shell
wh --token "$WORMHOLE_TOKEN" community list my-community
```

Create and remove a community:

```shell
wh --token "$WORMHOLE_TOKEN" community add my-community
wh --token "$WORMHOLE_TOKEN" community remove my-community
```

Associate routes with a community:

```shell
wh --token "$WORMHOLE_TOKEN" community add-route my-community route_id
wh --token "$WORMHOLE_TOKEN" community remove-route my-community route_id
```

Route and community identifiers can be names or sufficiently long partial IDs
where supported by Route Registry.

## Namespacing

If an additional command is specified after the options for `open`, Wormhole
runs that command in an isolated network namespace and forwards traffic through
Airlock and Piko. This prevents incoming connections from external sources and
helps isolate the app from other users on the node.

Namespaced mode is Linux-only. Non-Linux builds return `Not implemented` for
namespace setup. Linux systems must have user namespaces enabled through
`/proc/sys/user/max_user_namespaces`, and namespaced networking uses
`slirp4netns`.

Wormhole creates the following namespace types when running a command in
namespaced mode:

- PID
- mount
- net
- user
- IPC

The following directories are mounted:

- `/proc`
- `/dev/pts`
- `/run/user` as `tmpfs`

Podman compatibility mode adds extra bind mounts used by container workflows.

## Testing

Run the Go test suite with coverage:

```shell
make test
```

Additional checks:

```shell
make test-quality
make test-vuln
make coverage
make mocks
```

`make test-quality` requires `golangci-lint`; `make test-vuln` requires
`govulncheck`; `make mocks` requires `mockgen`.

## Developer Notes

- `internal/cmd/wh/wh.go` orchestrates `open` and embedded Airlock startup.
- `internal/routeregistry` contains the Route Registry client used by `open`,
  `route`, and `community` commands.
- `internal/selfheal` handles route registration retries and tunnel recovery.
- `internal/piko` wraps Piko upstream startup and connection logging.
- `internal/requester` wraps authenticated HTTP calls using the `X-Token`
  header and JSON content type.
- `internal/ns` owns Linux namespace setup and lifecycle behavior.

## Governance

Contributions are welcome. Contributors should look in `CONTRIBUTING.md` for
project guidelines on how to create and structure pull requests.

This project is licensed under the Apache 2.0 license with LLVM exception. The
full license text is available in `LICENSE`.

LLNL-CODE-2020712
