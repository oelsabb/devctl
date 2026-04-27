package cmd

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/graph"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
	"github.com/devctl/devctl/internal/ui"
)

type upOptions struct {
	serviceName string
	detach      bool
	noRemote    bool
	yes         bool
	timeout     int
	env         string
}

func newUpCmd() *cobra.Command {
	opts := &upOptions{}
	cmd := &cobra.Command{
		Use:   "up",
		Short: "Start services in dependency order",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUp(opts)
		},
	}
	cmd.Flags().StringVarP(&opts.serviceName, "service", "s", "", "start only this service (and its dependencies)")
	cmd.Flags().BoolVarP(&opts.detach, "detach", "d", false, "start without waiting for health checks")
	cmd.Flags().BoolVar(&opts.noRemote, "no-remote", false, "skip remote/cloud services")
	cmd.Flags().BoolVarP(&opts.yes, "yes", "y", false, "skip confirmation prompts")
	cmd.Flags().IntVarP(&opts.timeout, "timeout", "t", 60, "health check timeout in seconds")
	cmd.Flags().StringVar(&opts.env, "env", "", "environment profile (informational)")
	return cmd
}

func runUp(opts *upOptions) error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}
	if errs := cfg.Validate(); len(errs) > 0 {
		for _, e := range errs {
			ui.Error("%v", e)
		}
		return fmt.Errorf("config validation failed")
	}

	st, err := state.New()
	if err != nil {
		return err
	}

	// Determine which services to start.
	var names []string
	if opts.serviceName != "" {
		names, err = cfg.GetWithDeps(opts.serviceName)
		if err != nil {
			return err
		}
	} else {
		names = cfg.GetServiceNames()
	}

	// Filter remote if requested.
	if opts.noRemote {
		filtered := names[:0]
		for _, n := range names {
			if cfg.Services[n].Type != "remote" {
				filtered = append(filtered, n)
			}
		}
		names = filtered
	}

	// Build dependency sub-graph and get start order.
	depMap := make(map[string][]string, len(names))
	for _, n := range names {
		depMap[n] = cfg.Services[n].DependsOn
	}
	g := graph.BuildFrom(depMap)
	order, err := g.Subgraph(names).TopoSort()
	if err != nil {
		return fmt.Errorf("resolving start order: %w", err)
	}

	// Check for port conflicts before starting anything.
	if conflicts := checkPortConflicts(cfg, order); len(conflicts) > 0 {
		for _, c := range conflicts {
			ui.Warn("%s", c)
		}
		if !opts.yes && !ui.Confirm("Continue despite port conflicts?") {
			return fmt.Errorf("aborted")
		}
	}

	ui.Header(fmt.Sprintf("Starting services for project: %s", cfg.Project))

	ctx := context.Background()
	var started []string

	for _, name := range order {
		svcCfg := cfg.Services[name]

		// Warn about cost-sensitive services.
		if svcCfg.CostSensitive {
			ui.CostWarning(name)
			if !opts.yes && !ui.Confirm(fmt.Sprintf("Start %s?", name)) {
				ui.Info("Skipping %s", name)
				continue
			}
		}

		// Check if already running.
		svc, err := newService(svcCfg, cfg.Project, st)
		if err != nil {
			return err
		}
		info, _ := svc.Status(ctx)
		if info != nil && info.Status == service.StatusRunning {
			ui.Success("%s already running", name)
			started = append(started, name)
			continue
		}

		ui.Info("Starting %s...", name)
		if err := svc.Start(ctx); err != nil {
			ui.Error("Failed to start %s: %v", name, err)
			if err := rollback(ctx, cfg, st, started, opts.yes); err != nil {
				ui.Error("Rollback error: %v", err)
			}
			return fmt.Errorf("startup failed")
		}
		started = append(started, name)

		if !opts.detach && svcCfg.HealthCheck != nil {
			hctx, cancel := context.WithTimeout(ctx, time.Duration(opts.timeout)*time.Second)
			err := svc.HealthCheck(hctx)
			cancel()
			if err != nil {
				ui.Error("%s health check failed: %v", name, err)
				ui.Info("Last logs for %s:", name)
				svc.Logs(ctx, service.LogOptions{Lines: 30, Out: os.Stdout}) //nolint:errcheck
				if err := rollback(ctx, cfg, st, started, opts.yes); err != nil {
					ui.Error("Rollback error: %v", err)
				}
				return fmt.Errorf("health check failed for %s", name)
			}
			ui.Success("%s healthy%s", name, portSummary(svcCfg))
		} else {
			ui.Success("%s started%s", name, portSummary(svcCfg))
		}
	}

	fmt.Println()
	ui.Success("All services are running.")
	return nil
}

func rollback(ctx context.Context, cfg *config.Config, st *state.State, started []string, autoYes bool) error {
	if len(started) == 0 {
		return nil
	}
	if !autoYes {
		ui.Warn("Startup failed. Roll back already-started services?")
		if !ui.Confirm("Roll back?") {
			return nil
		}
	}
	for i := len(started) - 1; i >= 0; i-- {
		name := started[i]
		svc, err := newService(cfg.Services[name], cfg.Project, st)
		if err != nil {
			continue
		}
		ui.Info("Rolling back %s...", name)
		svc.Stop(ctx, false) //nolint:errcheck
	}
	return nil
}

func checkPortConflicts(cfg *config.Config, names []string) []string {
	var conflicts []string
	for _, name := range names {
		for _, portMapping := range cfg.Services[name].Ports {
			parts := strings.Split(portMapping, ":")
			hostPort := parts[0]
			if isPortInUse(hostPort) {
				conflicts = append(conflicts, fmt.Sprintf("port %s (needed by %s) is already in use", hostPort, name))
			}
		}
	}
	return conflicts
}

func isPortInUse(port string) bool {
	ln, err := net.Listen("tcp", "localhost:"+port)
	if err != nil {
		return true
	}
	ln.Close()
	return false
}

func portSummary(svc *config.ServiceConfig) string {
	if len(svc.Ports) == 0 {
		return ""
	}
	parts := strings.Split(svc.Ports[0], ":")
	return fmt.Sprintf(" on port %s", parts[0])
}
