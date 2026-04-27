# devctl

Orchestrate local and remote development services from a single config file.

```
devctl up              # start everything
devctl down            # stop everything
devctl status          # see what's running
devctl logs -s api -f  # follow logs for the api service
```

## Installation

```bash
git clone https://github.com/devctl/devctl
cd devctl
go build -o devctl .
# Move to a directory on your PATH, e.g. /usr/local/bin
sudo mv devctl /usr/local/bin/
```

## Quickstart

```bash
cd your-project
devctl init          # creates devctl.yml interactively
devctl doctor        # check your environment
devctl up            # start all services
devctl status        # verify everything is healthy
devctl down          # stop all services
```

## Config reference (`devctl.yml`)

See `devctl.example.yml` for a full working example. The top-level keys are:

| Key | Required | Description |
|-----|----------|-------------|
| `project` | yes | Name used to namespace Docker containers and state |
| `services` | yes | Map of service name → service config |

### Service types

#### `docker` — Docker containers

```yaml
services:
  postgres:
    type: docker
    image: postgres:16
    ports:
      - "5432:5432"       # host:container
    env:
      POSTGRES_USER: app
      POSTGRES_PASSWORD: app
    env_file: .env         # optional — merged with env
    healthcheck:
      type: tcp
      host: localhost
      port: 5432
      interval_seconds: 2
      timeout_seconds: 30
    stop:
      strategy: docker-stop
```

Containers are named `devctl-<project>-<service>` so they are easy to identify.

#### `process` — Local processes

```yaml
services:
  api:
    type: process
    command: uvicorn app.main:app --reload --port 8000
    cwd: backend           # working directory (relative to devctl.yml)
    env_file: .env
    env:
      PORT: "8000"
    depends_on:
      - postgres
    healthcheck:
      type: http
      url: http://localhost:8000/health
      timeout_seconds: 60
    stop:
      strategy: process-group
```

stdout/stderr are written to `.devctl/logs/<service>.log`.

#### `remote` — Cloud / pay-as-you-go instances

```yaml
services:
  gpu-instance:
    type: remote
    provider: aws
    instance_id: i-xxxxxxxxxxxx
    region: eu-central-1
    start:
      command: aws ec2 start-instances --instance-ids i-xxxxxxxxxxxx --region eu-central-1
    stop:
      command: aws ec2 stop-instances --instance-ids i-xxxxxxxxxxxx --region eu-central-1
    cost_sensitive: true   # requires confirmation; shown with $ in status
    auto_stop: true        # devctl down --remote will stop this
```

### Health check types

| Type | Config | Description |
|------|--------|-------------|
| `tcp` | `host`, `port` | TCP connect |
| `http` | `url` | HTTP GET, pass if status < 500 |
| `command` | `command` | Shell command, pass if exit code 0 |

Common options: `interval_seconds` (default 2), `timeout_seconds` (default 30).

## Command reference

### `devctl up`

Start services in dependency order.

```
Options:
  -s, --service <name>    Start only this service and its dependencies
  -d, --detach            Start without waiting for health checks
      --no-remote         Skip remote/cloud services
  -y, --yes               Skip confirmation prompts
  -t, --timeout <secs>    Health check timeout (default 60)
      --env <name>        Environment profile name (informational)
```

### `devctl down`

Stop services in reverse dependency order.

```
Options:
  -s, --service <name>    Stop only this service (and dependents)
      --remote            Also stop remote/cloud services
  -f, --force             Kill processes if graceful shutdown fails
  -y, --yes               Skip confirmation prompts
      --cleanup           Remove stopped containers and volumes
```

> **Safety:** Remote services with `cost_sensitive: true` always require
> confirmation unless `--yes` is passed. Only services started by devctl
> are stopped by default; use `--force` to override.

### `devctl restart`

Equivalent to `devctl down` followed by `devctl up`.

```
Options:
  -s, --service <name>
      --remote
  -f, --force
  -y, --yes
  -t, --timeout <secs>
```

### `devctl status`

Display a table with service name, type, status, health, port/URL, and ID.
Cost-sensitive services are marked with `$`.

### `devctl logs`

```
Options:
  -s, --service <name>    Show logs for one service
  -f, --follow            Follow output (like tail -f)
  -n, --lines <n>         Lines to show (default 100; 0 = all)
```

### `devctl doctor`

Checks:
- `devctl.yml` exists and is valid
- `docker` binary present; Docker daemon running
- Common binaries: `git`, `npm`, `python3`, `node`
- AWS CLI and credentials (if remote AWS services are configured)
- Configured ports are available
- Env files referenced in config exist

### `devctl init`

Interactively generates a starter `devctl.yml`. Use `--force` to overwrite.

### `devctl clean`

```
Options:
      --volumes    Also remove Docker volumes
  -f, --force      Skip confirmation prompt
```

Removes:
- Stale PID entries from `.devctl/state.json`
- Stopped devctl-managed Docker containers
- Log files in `.devctl/logs/`

## State management

devctl writes runtime state to `.devctl/`:

```
.devctl/
  state.json      # PIDs, container IDs, start times
  logs/
    api.log       # stdout+stderr for process services
    worker.log
```

Add `.devctl/` to `.gitignore`.

## Safety notes for remote / pay-as-you-go services

- Remote services are **never stopped** by `devctl down` unless `--remote` is passed.
- Services with `cost_sensitive: true` show a cost warning and require interactive
  confirmation before being started or stopped (bypass with `--yes`).
- devctl tracks which services *it* started. Services not in `state.json` are
  skipped during shutdown unless `--force` is used. This prevents accidentally
  stopping services managed by other tools.
- Logs are not available for remote services (they run elsewhere).

## Tips

```bash
# Start only the database layer
devctl up --service api          # starts postgres, redis, and api

# Hot-reload just the frontend
devctl restart --service frontend

# Tail logs across all services
devctl logs --lines 50

# Check everything before a demo
devctl doctor && devctl up --yes
```
