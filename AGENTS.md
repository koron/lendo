# AGENTS.md

Single-file Go CLI (`main.go`, package `main`, module `github.com/koron/lendo`, Go 1.25, no external dependencies). No tests exist yet. See `DESIGN.md` (Japanese: `DESIGN_ja.md`) for intended behavior.

## Commands

Use the Makefile; all targets accept `TEST_PACKAGE` (default `./...`), e.g. `make test TEST_PACKAGE=.`:

- `make build` — `go build -gcflags '-e' ./...`, outputs to `_build/` when a `main` package exists.
- `make test` / `make race` / `make bench` / `make cover` (writes `tmp/cover.html`).
- `make vet`, `make staticcheck` (requires `staticcheck` installed separately), `make checkall` (vet + staticcheck).
- `make clean` — removes `_build/`, `tags`, `tmp/`.

CI (`.github/workflows/go.yml`) uses Go `oldstable` and only runs `go test ./...` plus cross-platform builds (linux/amd64, arm64; darwin; freebsd; windows). It does not run vet/staticcheck.

## What lendo does

Temporarily grants one user passwordless `sudo` for one absolute command path, then revokes it after `-limit` uses (default 1), `-timeout` (default `100s`), or signal. Usage: `lendo [-runas <user>] [-limit N] [-timeout D] <target-user> <command-path>`.

## Non-obvious implementation facts

- Everything is in `main.go`; global mutable state (`sudoersFile`, `sudoersDir`, `sudoCmd`, `visudoCmd`, `monitor`, `journalctlCmd`) is set once by `verifyPrecondLendo()` before flag parsing. Tests or refactors must respect that ordering.
- Runtime preconditions are Unix-only in practice despite the Windows CI build: it requires `/etc` or `/usr/local/etc` containing `sudoers` + `sudoers.d` in the same dir with an `@includedir`/`#includedir` line, plus `sudo` and `visudo` in fixed paths (`/usr/bin`, `/usr/local/bin`, `/usr/sbin`, `/usr/local/sbin`). On Linux it also requires `journalctl` in `/usr/bin` and switches monitoring to journald; otherwise it tails `/var/log/auth.log` from EOF.
- Sudoers file lifecycle: write `.lendo-<pid>` with mode `0440` (O_EXCL) → validate with `visudo -cqf` → `os.Rename` to `lendo-<pid>` → delete on exit. `cleanupStaleSudoers` removes leftover `lendo-*`/`.lendo-*` files whose PID is dead (via `Signal(0)`). Preserve the dot-prefix/rename ordering and PID naming.
- Execution counting is log-regex matching (`USER=`/`COMMAND=`), not command wrapping. Keep `regexp.QuoteMeta` on all user-supplied values in regexes.
- `main` uses `signal.NotifyContext` (SIGINT/SIGTERM) and `log.Fatal` on error; `lendoRun` returns errors instead of exiting directly.
