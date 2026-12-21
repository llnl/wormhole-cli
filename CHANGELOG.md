# Changelog

## v0.1.4 (December 21, 2026)

* Add `wh get token` command to get a Wormhole token from the Token Service using Kerberos, printed as text or JSON (`--output json`)
* Add `--save` option to `wh get token` to write the token to `~/.config/wormhole/token`, which `--token` falls back to when not otherwise set
* `--endpoint` and `--token` are now only required by commands that use the route registry

## v0.1.2 (August 5, 2026)

* **Breaking**: TOML config keys now use hyphens (`app-port`, `allowed-users`) instead of underscores (`app_port`, `allowed_users`)
* Consolidate flag definitions and source resolution into `internal/cmd/wh/args` package
* Remove `urfave/cli-altsrc` vendored dependency

## v0.1.1 (July 30, 2026)

* Add support for setting default parameters with layerable TOML configuration files
* Default configuration file is `/etc/wormhole/cli.toml`

## v0.1.0 (July 23, 2026)

* Initial open source release

