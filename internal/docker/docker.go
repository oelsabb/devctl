package docker

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/health"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
)

type DockerService struct {
	cfg         *config.ServiceConfig
	projectName string
	st          *state.State
}

func New(cfg *config.ServiceConfig, projectName string, st *state.State) *DockerService {
	return &DockerService{cfg: cfg, projectName: projectName, st: st}
}

func (d *DockerService) Name() string { return d.cfg.Name }

func (d *DockerService) containerName() string {
	return fmt.Sprintf("devctl-%s-%s", d.projectName, d.cfg.Name)
}

func (d *DockerService) Start(ctx context.Context) error {
	name := d.containerName()

	// Remove existing stopped container with same name.
	exec.CommandContext(ctx, "docker", "rm", "-f", name).Run() //nolint:errcheck

	args := []string{"run", "-d", "--name", name}
	for _, port := range d.cfg.Ports {
		args = append(args, "-p", port)
	}
	if d.cfg.EnvFile != "" {
		args = append(args, "--env-file", d.cfg.EnvFile)
	}
	for k, v := range d.cfg.Env {
		args = append(args, "-e", fmt.Sprintf("%s=%s", k, v))
	}
	args = append(args, d.cfg.Image)

	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker run %s: %w\n%s", d.cfg.Image, err, strings.TrimSpace(string(out)))
	}

	containerID := strings.TrimSpace(string(out))
	if len(containerID) > 12 {
		containerID = containerID[:12]
	}

	d.st.Set(&state.ServiceState{
		Name:            d.cfg.Name,
		Type:            "docker",
		Status:          "running",
		ContainerID:     containerID,
		StartedAt:       time.Now(),
		StartedByDevctl: true,
		Command:         "docker run " + d.cfg.Image,
		Ports:           d.cfg.Ports,
	})
	return d.st.Save()
}

func (d *DockerService) Stop(ctx context.Context, force bool) error {
	ss := d.st.Get(d.cfg.Name)
	name := d.containerName()

	if ss != nil && !ss.StartedByDevctl && !force {
		return fmt.Errorf("service %s was not started by devctl; pass --force to stop it", d.cfg.Name)
	}

	stopCmd := "stop"
	if force {
		stopCmd = "rm"
	}

	target := name
	if ss != nil && ss.ContainerID != "" {
		target = ss.ContainerID
	}

	args := []string{stopCmd, target}
	if force {
		args = []string{"rm", "-f", target}
	}

	cmd := exec.CommandContext(ctx, "docker", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Container may already be stopped/removed — not necessarily an error.
		if !strings.Contains(string(out), "No such container") {
			return fmt.Errorf("docker %s %s: %w\n%s", stopCmd, target, err, strings.TrimSpace(string(out)))
		}
	}

	d.st.Remove(d.cfg.Name)
	return d.st.Save()
}

func (d *DockerService) Status(ctx context.Context) (*service.Info, error) {
	info := &service.Info{
		Name:          d.cfg.Name,
		Type:          "docker",
		Ports:         d.cfg.Ports,
		CostSensitive: d.cfg.CostSensitive,
	}

	ss := d.st.Get(d.cfg.Name)
	if ss != nil {
		info.ContainerID = ss.ContainerID
	}

	name := d.containerName()
	cmd := exec.CommandContext(ctx, "docker", "inspect", "--format",
		"{{.State.Status}}", name)
	out, err := cmd.Output()
	if err != nil {
		info.Status = service.StatusStopped
		return info, nil
	}

	dockerStatus := strings.TrimSpace(string(out))
	switch dockerStatus {
	case "running":
		info.Status = service.StatusRunning
	case "exited", "dead", "removing":
		info.Status = service.StatusStopped
	default:
		info.Status = service.StatusUnknown
	}
	return info, nil
}

func (d *DockerService) Logs(ctx context.Context, opts service.LogOptions) error {
	name := d.containerName()
	args := []string{"logs"}
	if opts.Follow {
		args = append(args, "-f")
	}
	if opts.Lines > 0 {
		args = append(args, "--tail", fmt.Sprintf("%d", opts.Lines))
	}
	args = append(args, name)

	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout = opts.Out
	cmd.Stderr = opts.Out
	return cmd.Run()
}

func (d *DockerService) HealthCheck(ctx context.Context) error {
	return health.Check(ctx, d.cfg.HealthCheck)
}

// IsAvailable returns true if Docker CLI is accessible and daemon is running.
func IsAvailable() error {
	cmd := exec.Command("docker", "info")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker daemon not reachable: %w", err)
	}
	return nil
}

// ListProjectContainers returns container IDs managed by devctl for this project.
func ListProjectContainers(projectName string) ([]string, error) {
	cmd := exec.Command("docker", "ps", "-a",
		"--filter", fmt.Sprintf("name=devctl-%s-", projectName),
		"--format", "{{.Names}}")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var names []string
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		if name := strings.TrimSpace(scanner.Text()); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}
