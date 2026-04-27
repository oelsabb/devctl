package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devctl/devctl/internal/ui"
)

func newInitCmd() *cobra.Command {
	var projectName string
	var force bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Generate a starter devctl.yml",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit(projectName, force)
		},
	}
	cmd.Flags().StringVar(&projectName, "project", "", "project name (default: current directory name)")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite existing devctl.yml")
	return cmd
}

func runInit(projectName string, force bool) error {
	const outFile = "devctl.yml"

	if _, err := os.Stat(outFile); err == nil && !force {
		return fmt.Errorf("%s already exists; use --force to overwrite", outFile)
	}

	ui.Header("devctl init")

	// Derive project name.
	if projectName == "" {
		cwd, _ := os.Getwd()
		parts := strings.Split(strings.ReplaceAll(cwd, "\\", "/"), "/")
		projectName = parts[len(parts)-1]
		projectName = ui.Prompt("Project name", projectName)
	}

	ui.Info("Configure services (press Enter to skip any service type)")
	addDocker := ui.Confirm("Add a Postgres database (Docker)?")
	addRedis := ui.Confirm("Add a Redis cache (Docker)?")
	addAPI := ui.Confirm("Add a backend API (process)?")
	addFrontend := ui.Confirm("Add a frontend app (process)?")
	addRemote := ui.Confirm("Add a remote/cloud service?")

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("project: %s\n\nservices:\n", projectName))

	if addDocker {
		sb.WriteString(postgresSnippet())
	}
	if addRedis {
		sb.WriteString(redisSnippet())
	}
	if addAPI {
		deps := buildDeps(addDocker, addRedis)
		sb.WriteString(apiSnippet(deps))
	}
	if addFrontend {
		apiDep := ""
		if addAPI {
			apiDep = "    depends_on:\n      - api\n"
		}
		sb.WriteString(frontendSnippet(apiDep))
	}
	if addRemote {
		sb.WriteString(remoteSnippet())
	}

	if err := os.WriteFile(outFile, []byte(sb.String()), 0644); err != nil {
		return fmt.Errorf("writing %s: %w", outFile, err)
	}

	ui.Success("Created %s", outFile)
	ui.Info("Edit it to match your project, then run: devctl up")
	return nil
}

func buildDeps(postgres, redis bool) string {
	var deps []string
	if postgres {
		deps = append(deps, "      - postgres")
	}
	if redis {
		deps = append(deps, "      - redis")
	}
	if len(deps) == 0 {
		return ""
	}
	return "    depends_on:\n" + strings.Join(deps, "\n") + "\n"
}

func postgresSnippet() string {
	return `  postgres:
    type: docker
    image: postgres:16
    ports:
      - "5432:5432"
    env:
      POSTGRES_USER: app
      POSTGRES_PASSWORD: app
      POSTGRES_DB: app
    healthcheck:
      type: tcp
      host: localhost
      port: 5432
      timeout_seconds: 30
    stop:
      strategy: docker-stop

`
}

func redisSnippet() string {
	return `  redis:
    type: docker
    image: redis:7
    ports:
      - "6379:6379"
    healthcheck:
      type: tcp
      host: localhost
      port: 6379
      timeout_seconds: 30

`
}

func apiSnippet(deps string) string {
	return `  api:
    type: process
    command: uvicorn app.main:app --reload --port 8000
    cwd: backend
    env_file: .env
` + deps + `    healthcheck:
      type: http
      url: http://localhost:8000/health
      timeout_seconds: 60
    stop:
      strategy: process-group

`
}

func frontendSnippet(apiDep string) string {
	return `  frontend:
    type: process
    command: npm run dev
    cwd: frontend
` + apiDep + `    healthcheck:
      type: http
      url: http://localhost:3000
      timeout_seconds: 60

`
}

func remoteSnippet() string {
	return `  gpu-instance:
    type: remote
    provider: aws
    instance_id: i-xxxxxxxxxxxx
    region: eu-central-1
    start:
      command: aws ec2 start-instances --instance-ids i-xxxxxxxxxxxx --region eu-central-1
    stop:
      command: aws ec2 stop-instances --instance-ids i-xxxxxxxxxxxx --region eu-central-1
    cost_sensitive: true
    auto_stop: true

`
}
