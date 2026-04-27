package remote

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
)

type RemoteService struct {
	cfg         *config.ServiceConfig
	projectName string
	st          *state.State
}

func New(cfg *config.ServiceConfig, projectName string, st *state.State) *RemoteService {
	return &RemoteService{cfg: cfg, projectName: projectName, st: st}
}

func (r *RemoteService) Name() string { return r.cfg.Name }

func (r *RemoteService) Start(ctx context.Context) error {
	if r.cfg.Start == nil || r.cfg.Start.Command == "" {
		return fmt.Errorf("service %s: no start command configured", r.cfg.Name)
	}

	out, err := runShell(ctx, r.cfg.Start.Command)
	if err != nil {
		return fmt.Errorf("starting remote service %s: %w\n%s", r.cfg.Name, err, strings.TrimSpace(out))
	}

	r.st.Set(&state.ServiceState{
		Name:            r.cfg.Name,
		Type:            "remote",
		Status:          "running",
		StartedAt:       time.Now(),
		StartedByDevctl: true,
		Command:         r.cfg.Start.Command,
	})
	return r.st.Save()
}

func (r *RemoteService) Stop(ctx context.Context, force bool) error {
	ss := r.st.Get(r.cfg.Name)
	if ss != nil && !ss.StartedByDevctl && !force {
		return fmt.Errorf("service %s was not started by devctl; pass --force to stop it", r.cfg.Name)
	}

	if r.cfg.Stop == nil || r.cfg.Stop.Command == "" {
		r.st.Remove(r.cfg.Name)
		return r.st.Save()
	}

	out, err := runShell(ctx, r.cfg.Stop.Command)
	if err != nil {
		return fmt.Errorf("stopping remote service %s: %w\n%s", r.cfg.Name, err, strings.TrimSpace(out))
	}

	r.st.Remove(r.cfg.Name)
	return r.st.Save()
}

func (r *RemoteService) Status(ctx context.Context) (*service.Info, error) {
	ss := r.st.Get(r.cfg.Name)
	info := &service.Info{
		Name:          r.cfg.Name,
		Type:          "remote",
		CostSensitive: r.cfg.CostSensitive,
	}
	if r.cfg.Provider != "" {
		info.URL = fmt.Sprintf("%s/%s", r.cfg.Provider, r.cfg.InstanceID)
	}

	if ss == nil {
		info.Status = service.StatusUnknown
		return info, nil
	}

	info.Status = service.Status(ss.Status)
	return info, nil
}

func (r *RemoteService) Logs(ctx context.Context, opts service.LogOptions) error {
	return fmt.Errorf("logs not supported for remote services")
}

func (r *RemoteService) HealthCheck(ctx context.Context) error {
	// Remote services don't have built-in health checks in the base implementation.
	// The state records "running" after the start command succeeds.
	return nil
}

func runShell(ctx context.Context, command string) (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}
