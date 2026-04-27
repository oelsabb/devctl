package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/state"
	"github.com/devctl/devctl/internal/ui"
)

type cleanOptions struct {
	volumes bool
	force   bool
}

func newCleanCmd() *cobra.Command {
	opts := &cleanOptions{}
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Remove runtime state, stopped containers, and log files",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runClean(opts)
		},
	}
	cmd.Flags().BoolVar(&opts.volumes, "volumes", false, "also remove Docker volumes")
	cmd.Flags().BoolVarP(&opts.force, "force", "f", false, "skip confirmation prompt")
	return cmd
}

func runClean(opts *cleanOptions) error {
	if !opts.force {
		ui.Warn("This will remove .devctl/ state files and stopped devctl containers.")
		if !ui.Confirm("Continue?") {
			return fmt.Errorf("aborted")
		}
	}

	ui.Header("Cleaning up")
	ctx := context.Background()

	// Load config for project name.
	cfg, _ := config.Load(cfgFile)
	projectName := ""
	if cfg != nil {
		projectName = cfg.Project
	}

	// Remove stale PID entries from state.
	st, err := state.New()
	if err == nil {
		for name, ss := range st.Services {
			if ss.PID > 0 {
				proc, err := os.FindProcess(ss.PID)
				if err != nil || !isProcessAlive(proc) {
					st.Remove(name)
					ui.Success("Removed stale state entry: %s (pid %d exited)", name, ss.PID)
				}
			}
		}
		st.Save() //nolint:errcheck
	}

	// Remove stopped devctl containers.
	if projectName != "" && hasBinary("docker") {
		removeStoppedContainers(ctx, projectName, opts.volumes)
	}

	// Remove log files.
	if entries, err := os.ReadDir(state.LogsDir); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".log") {
				path := state.LogsDir + "/" + e.Name()
				if err := os.Remove(path); err == nil {
					ui.Success("Removed %s", path)
				}
			}
		}
	}

	fmt.Println()
	ui.Success("Clean complete.")
	return nil
}

func removeStoppedContainers(ctx context.Context, project string, includeVolumes bool) {
	// List devctl containers for this project.
	out, err := exec.CommandContext(ctx, "docker", "ps", "-a",
		"--filter", fmt.Sprintf("name=devctl-%s-", project),
		"--filter", "status=exited",
		"--format", "{{.Names}}").Output()
	if err != nil {
		return
	}

	for _, name := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		args := []string{"rm"}
		if includeVolumes {
			args = append(args, "-v")
		}
		args = append(args, name)
		if err := exec.CommandContext(ctx, "docker", args...).Run(); err == nil {
			ui.Success("Removed container %s", name)
		}
	}

	if includeVolumes {
		pruneArgs := []string{"volume", "prune", "-f",
			"--filter", fmt.Sprintf("label=com.devctl.project=%s", project)}
		exec.CommandContext(ctx, "docker", pruneArgs...).Run() //nolint:errcheck
	}
}

func isProcessAlive(proc *os.Process) bool {
	if proc == nil {
		return false
	}
	return checkRunningClean(proc)
}
