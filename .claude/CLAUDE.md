# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Coding discipline

- **Error wrapping:** always use `fmt.Errorf("context: %w", err)` — never discard or stringify errors without wrapping.
- **Tests:** use the stdlib `testing` package only (`t.Fatal`, `t.Error`, `t.Helper`). No testify or other assertion libraries.
- **Intentionally ignored errors:** suppress with `//nolint:errcheck` on the same line (e.g. best-effort log flush on shutdown). Don't silently drop errors that indicate real failure.
- **Platform-specific code:** split via filename suffixes (`_unix.go`, `_windows.go`), not build constraint comments. Keep the shared logic in the base file.
- **Comments:** only for non-obvious invariants or workarounds. Don't describe what the code does — name things so it's self-evident.
- **No global state** outside of the Cobra `cfgFile` flag in `cmd/root.go`. Pass config and state explicitly through function arguments.

## Git policy

- **Commit message format:** `type:short-description` (conventional commits, no space after colon). Common types: `feat`, `fix`, `refactor`, `test`, `docs`, `chore`.
- **One logical change per commit.** Don't bundle unrelated fixes.
- **Branch from `main`.** PRs target `main`.
- **No force-push to `main`.**
- **NEVER commit or push without explicit user approval.** Always show what will be committed (files and summary) and wait for confirmation before running `git commit` or `git push`.

## Commands

```bash
# Build
go build -o devctl .

# Run all tests
go test ./...

# Run a single test
go test ./internal/config/... -run TestName

# Lint (if golangci-lint is available)
golangci-lint run

# Run after building
./devctl up
```

## Architecture

`devctl` is a Go CLI (Cobra, Go 1.21) that orchestrates local and remote dev services from `devctl.yml`.

### Request flow

1. A Cobra command in `cmd/` loads config via `internal/config`, loads state via `internal/state`, builds a `graph.Graph` from `depends_on` edges, and gets a topological start order (or reversed order for shutdown).
2. For each service in order, `cmd/factory.go:newService()` dispatches by `type` to one of three concrete implementations: `internal/docker`, `internal/process`, or `internal/remote`.
3. Each implementation satisfies the `service.Service` interface (`internal/service/service.go`): `Start`, `Stop`, `Status`, `Logs`, `HealthCheck`.
4. After starting, `internal/health` polls the service's healthcheck config until it passes or times out.
5. Runtime state (PIDs, container IDs, `started_by_devctl` flag) is persisted to `.devctl/state.json` via `internal/state`. Only services with `started_by_devctl=true` are stopped on `devctl down`, preventing accidental shutdown of externally-managed services.

### Key packages

| Package | Role |
|---|---|
| `cmd/` | Cobra commands; each file is one command |
| `cmd/factory.go` | `newService()` — the only place that knows all three concrete types |
| `internal/config` | YAML parsing, validation, `GetWithDeps()` for transitive dep resolution |
| `internal/graph` | DAG with `TopoSort()` / `Reverse()` / `Subgraph()` |
| `internal/service` | `Service` interface + `Info`/`Status` types |
| `internal/state` | Mutex-protected `.devctl/state.json` read/write |
| `internal/health` | Polling loop for `tcp`, `http`, `command` health checks |
| `internal/process` | Process service; platform split: `process_unix.go` / `process_windows.go` |
| `internal/docker` | Docker service via `docker` CLI subprocess calls |
| `internal/remote` | Remote/cloud service — runs arbitrary start/stop shell commands |
| `internal/ui` | Terminal output helpers (color, tables, confirm prompts) |

### Adding a new service type

1. Create `internal/<type>/` implementing `service.Service`.
2. Register it in `cmd/factory.go:newService()`.
3. Add validation in `internal/config/config.go:validateService()`.

### State and safety invariants

- `state.StartedByDevctl` is the gate for shutdown — never stop a service that devctl didn't start unless `--force` is passed.
- `cost_sensitive: true` services always prompt before start/stop regardless of `--yes`... except `--yes` bypasses that too (intentional CLI escape hatch).
- Startup rollback in `cmd/up.go:rollback()` stops already-started services in reverse order when a later service fails.
