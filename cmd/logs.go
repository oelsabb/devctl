package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
)

type logsOptions struct {
	serviceName string
	follow      bool
	lines       int
}

func newLogsCmd() *cobra.Command {
	opts := &logsOptions{}
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Stream or display service logs",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLogs(opts)
		},
	}
	cmd.Flags().StringVarP(&opts.serviceName, "service", "s", "", "show logs for this service only")
	cmd.Flags().BoolVarP(&opts.follow, "follow", "f", false, "follow log output")
	cmd.Flags().IntVarP(&opts.lines, "lines", "n", 100, "number of lines to show (0 = all)")
	return cmd
}

func runLogs(opts *logsOptions) error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}
	st, err := state.New()
	if err != nil {
		return err
	}

	var targets []string
	if opts.serviceName != "" {
		if _, ok := cfg.Services[opts.serviceName]; !ok {
			return fmt.Errorf("service %q not found", opts.serviceName)
		}
		targets = []string{opts.serviceName}
	} else {
		targets = cfg.GetServiceNames()
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	logOpts := service.LogOptions{
		Follow: opts.follow,
		Lines:  opts.lines,
		Out:    os.Stdout,
	}

	if len(targets) == 1 {
		// Single service: stream directly.
		svcCfg := cfg.Services[targets[0]]
		svc, err := newService(svcCfg, cfg.Project, st)
		if err != nil {
			return err
		}
		return svc.Logs(ctx, logOpts)
	}

	// Multiple services: show last N lines from each.
	for _, name := range targets {
		svcCfg := cfg.Services[name]
		svc, err := newService(svcCfg, cfg.Project, st)
		if err != nil {
			continue
		}
		fmt.Printf("\n=== %s ===\n", name)
		svc.Logs(ctx, service.LogOptions{Lines: opts.lines, Out: os.Stdout}) //nolint:errcheck
	}
	return nil
}
