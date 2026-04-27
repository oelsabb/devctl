package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/graph"
	"github.com/devctl/devctl/internal/health"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
	"github.com/devctl/devctl/internal/ui"
)

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show status of all services",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatus()
		},
	}
}

func runStatus() error {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}
	st, err := state.New()
	if err != nil {
		return err
	}

	// Display in dependency order.
	depMap := make(map[string][]string)
	for name, svc := range cfg.Services {
		depMap[name] = svc.DependsOn
	}
	order, err := graph.BuildFrom(depMap).TopoSort()
	if err != nil {
		order = cfg.GetServiceNames()
	}

	ctx := context.Background()

	ui.Header(fmt.Sprintf("Services — %s", cfg.Project))

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Service", "Type", "Status", "Health", "Port/URL", "ID", "Cost"})
	table.SetBorder(false)
	table.SetColumnSeparator("  ")
	table.SetHeaderAlignment(tablewriter.ALIGN_LEFT)
	table.SetAlignment(tablewriter.ALIGN_LEFT)
	table.SetHeaderLine(true)

	for _, name := range order {
		svcCfg := cfg.Services[name]
		svc, err := newService(svcCfg, cfg.Project, st)
		if err != nil {
			continue
		}

		info, _ := svc.Status(ctx)
		if info == nil {
			info = &service.Info{Name: name, Type: svcCfg.Type, Status: service.StatusUnknown}
		}

		// Run health check quickly (1 attempt).
		healthStr := "—"
		if svcCfg.HealthCheck != nil && info.Status == service.StatusRunning {
			hctx, cancel := context.WithTimeout(ctx, 3000*1000*1000) // 3s
			err := health.Once(hctx, svcCfg.HealthCheck)
			cancel()
			if err == nil {
				healthStr = ui.Green("OK")
			} else {
				healthStr = ui.Red("FAIL")
			}
		}

		statusStr := ui.StatusIcon(string(info.Status)) + " " + string(info.Status)

		portStr := portOrURL(info, svcCfg)

		idStr := ""
		if info.PID > 0 {
			idStr = fmt.Sprintf("pid:%d", info.PID)
		} else if info.ContainerID != "" {
			idStr = info.ContainerID[:min(12, len(info.ContainerID))]
		}

		costStr := ""
		if svcCfg.CostSensitive {
			costStr = ui.Yellow("$")
		}

		table.Append([]string{
			name, svcCfg.Type, statusStr, healthStr, portStr, idStr, costStr,
		})
	}
	table.Render()
	return nil
}

func portOrURL(info *service.Info, cfg *config.ServiceConfig) string {
	if cfg.HealthCheck != nil && cfg.HealthCheck.URL != "" {
		return cfg.HealthCheck.URL
	}
	if len(info.Ports) > 0 {
		parts := strings.Split(info.Ports[0], ":")
		return ":" + parts[0]
	}
	if cfg.InstanceID != "" {
		return cfg.InstanceID
	}
	return "—"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
