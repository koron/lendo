# lendo

[![PkgGoDev](https://pkg.go.dev/badge/github.com/koron/lendo)](https://pkg.go.dev/github.com/koron/lendo)
[![Actions/Go](https://github.com/koron/lendo/actions/workflows/go.yml/badge.svg)](https://github.com/koron/lendo/actions/workflows/go.yml)

English | [日本語](README_ja.md)

`lendo` ("sudo, lend it") is a CLI tool that temporarily grants a specified user permission to run a specified command via `sudo`, and automatically revokes the permission when any of the following occurs: the execution count limit is reached, the timeout expires, or the process exits.

It is designed as a human-in-the-loop "one more step" (approval gate) for reviewing and running temporary `sudo` grants proposed by an AI. The command line is designed so that "who is granted what, as whom, how many times, and for how long" can be seen at a glance.

## Installation

Go 1.25 or later is required.

```sh
go install github.com/koron/lendo@latest
```

Or clone the repository and build it:

```sh
git clone https://github.com/koron/lendo.git
cd lendo
make build   # the binary is generated in _build/
```

## Usage

```text
lendo [-runas <user>] [-limit <count>] [-timeout <duration>] <target-user> <command-path>
```

### Arguments

| Argument | Description |
| --- | --- |
| `<target-user>` | Username temporarily permitted to run `sudo` (e.g., `ai-audit`) |
| `<command-path>` | **Full path** to the command to permit (e.g., `/usr/sbin/service`). It is verified to be an existing executable file |

### Flags

No short flags are provided; only long flag names with clear meanings are accepted.

| Flag | Default | Description |
| --- | --- | --- |
| `-runas <user>` | `root` | User to run as (equivalent to the `sudo -u` target) |
| `-limit <count>` | `1` | Number of allowed executions. Must be `1` or greater. Defaults to single-use |
| `-timeout <duration>` | `100s` | Relative duration until expiration. Accepts `time.ParseDuration` format (e.g., `100s`, `3m`). Acts as a fail-safe if the granted command is never executed |

### Examples

Grant `ai-audit` one `sudo` execution of `/usr/sbin/service` for 100 seconds:

```sh
sudo lendo ai-audit /usr/sbin/service
```

Grant `deploy` up to three executions of `/usr/local/bin/backup.sh` as `www-data` for 5 minutes:

```sh
sudo lendo -runas www-data -limit 3 -timeout 5m deploy /usr/local/bin/backup.sh
```

`lendo` itself does not run the command. During the grant period, the target user can run the command with regular `sudo`. The grant is revoked when `lendo` exits.

## Prerequisites

`lendo` must be run as root (or as a user able to write to `sudoers` and run `visudo`). On startup, it checks the following and exits with an error if any requirement is not met:

- `sudoers` and `sudoers.d` exist in the same directory under `/etc` or `/usr/local/etc`
- `sudoers` contains a line `@includedir <sudoers.d path>` or `#includedir <sudoers.d path>`
- `sudo` is present in `/usr/bin` or `/usr/local/bin`
- `visudo` is present in `/usr/sbin` or `/usr/local/sbin`
- On Linux, `journalctl` is present in `/usr/bin` (used to monitor execution counts)

## How it works

1. **Validation and rule installation** — Validates the arguments and `<command-path>` (full path and executable file), then generates a temporary `sudoers` rule (e.g., `ai-audit ALL=(root) NOPASSWD: /usr/sbin/service`). It is installed into `sudoers.d` only after passing syntax verification with `visudo -cqf`.
2. **Execution monitoring and waiting** — Monitors system logs to detect `sudo` executions of `<command-path>` by `<target-user>` and counts down the remaining executions. Concurrently waits for `-timeout` expiration and for `SIGINT` / `SIGTERM`. On Linux it monitors journald (`journalctl -f`); on non-Linux systems it monitors `/var/log/auth.log` from EOF.
3. **Expiration and cleanup** — Removes the temporary rule and exits as soon as either the `-limit` executions are detected or `-timeout` elapses (whichever comes first). It also removes the rule on signal receipt. Leftover temporary files (`lendo-<pid>` / `.lendo-<pid>`) from abnormal termination are collected on the next run when their PID is no longer alive.

Judgment of whether a command is appropriate or safe is left to the human running the command; the tool does not make automated judgments. Its responsibility is limited to checking that the executable file exists and that the `sudoers` syntax is sound.

For design details, see [DESIGN.md](DESIGN.md) (Japanese version: [DESIGN_ja.md](DESIGN_ja.md)). The Japanese README is available as [README_ja.md](README_ja.md).

## Development

```sh
make build        # build (outputs to _build/)
make test         # run tests
make vet          # go vet
make checkall     # vet + staticcheck
make clean        # remove _build/, tmp/, and tags
```

## License

[MIT](LICENSE)
