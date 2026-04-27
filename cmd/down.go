package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/graph"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
	"github.com/devctl/devctl/internal/ui"
)

type downOptions struct {
	serviceName string
	withRemote  bool
	force       bool
	yes         bool
	cleanup     bool
}

func newDownCmd() *cobra.Command {
	opts := &downOptions{}
	cmd := &cobra.Command{
		Use:   "down",
		Short: "Stop services in reverse dependency order",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDown(opts)
		},
	}
	cmd.Flags().StringVarP(&opts.serviceName, "service", "s", "", "stop only this service (and its dependents)")
	cmd.Flags().BoolVar(&opts.withRemote, "remote", false, "include remote/cloud services")
	cmd.Flags().BoolVarP(&opts.force, "force", "f", false, "kill processes if graceful shutdown fails")
	cmd.Flags().BoolVarP(&opts.yes, "yes", "y", false, "skip confirmation prompts")
	cmd.Flags().BoolVar(&opts.cleanup, "cleanup", false, "remove containers, networks, and volumes")
	return cmd
}

func runDown(opts *downOptions) error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}

	st, err := state.New()
	if err != nil {
		return err
	}

	// Determine services to stop.
	var names []string
	if opts.serviceName != "" {
		names, err = cfg.GetWithDeps(opts.serviceName)
		if err != nil {
			return err
		}
	} else {
		names = cfg.GetServiceNames()
	}

	// Filter remote unless --remote is passed.
	if !opts.withRemote {
		filtered := names[:0]
		for _, n := range names {
			if cfg.Services[n].Type != "remote" {
				filtered = append(filtered, n)
			}
		}
		names = filtered
	}

	// Build sub-graph and get reverse order (dependents first).
	depMap := make(map[string][]string, len(names))
	for _, n := range names {
		depMap[n] = cfg.Services[n].DependsOn
	}
	order, err := graph.BuildFrom(depMap).Subgraph(names).Reverse()
	if err != nil {
		return fmt.Errorf("resolving shutdown order: %w", err)
	}

	ui.Header(fmt.Sprintf("Stopping services for project: %s", cfg.Project))

	ctx := context.Background()
	for _, name := range order {
		svcCfg := cfg.Services[name]

		ss := st.Get(name)
		if ss == nil {
			// Check live status.
			svc, err := newService(svcCfg, cfg.Project, st)
			if err != nil {
				continue
			}
			info, _ := svc.Status(ctx)
			if info == nil || info.Status == service.StatusStopped {
				ui.Info("%s already stopped", name)
				continue
			}
		}

		if svcCfg.CostSensitive && !opts.yes {
			ui.CostWarning(name)
			if !ui.Confirm(fmt.Sprintf("Stop %s?", name)) {
				ui.Info("Skipping %s", name)
				continue
			}
		}

		if ss != nil && !ss.StartedByDevctl && !opts.force {
			ui.Warn("Skipping %s (not started by devctl; use --force to override)", name)
			continue
		}

		ui.Info("Stopping %s...", name)
		svc, err := newService(svcCfg, cfg.Project, st)
		if err != nil {
			ui.Error("Cannot stop %s: %v", name, err)
			continue
		}
		if err := svc.Stop(ctx, opts.force); err != nil {
			ui.Error("Failed to stop %s: %v", name, err)
			if opts.force {
				st.Remove(name)
				st.Save() //nolint:errcheck
			}
		} else {
			ui.Success("%s stopped", name)
		}
	}

	fmt.Println()
	ui.Success("All services stopped.")
	return nil
}
