package process

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/health"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
)

type ProcessService struct {
	cfg         *config.ServiceConfig
	projectName string
	st          *state.State
}

func New(cfg *config.ServiceConfig, projectName string, st *state.State) *ProcessService {
	return &ProcessService{cfg: cfg, projectName: projectName, st: st}
}

func (p *ProcessService) Name() string { return p.cfg.Name }

func (p *ProcessService) Start(ctx context.Context) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", p.cfg.Command)
	} else {
		cmd = exec.Command("sh", "-c", p.cfg.Command)
	}

	if p.cfg.CWD != "" {
		cmd.Dir = p.cfg.CWD
	}

	cmd.Env = buildEnv(p.cfg)
	prepareCmd(cmd)

	logPath := state.LogFile(p.cfg.Name)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("opening log file: %w", err)
	}

	cmd.Stdout = logFile
	cmd.Stderr = logFile

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("starting %s: %w", p.cfg.Name, err)
	}

	p.st.Set(&state.ServiceState{
		Name:            p.cfg.Name,
		Type:            "process",
		Status:          "running",
		PID:             cmd.Process.Pid,
		StartedAt:       time.Now(),
		StartedByDevctl: true,
		Command:         p.cfg.Command,
		Ports:           p.cfg.Ports,
	})
	if err := p.st.Save(); err != nil {
		return err
	}

	// Update state when process exits.
	go func() {
		defer logFile.Close()
		cmd.Wait()
		ss := p.st.Get(p.cfg.Name)
		if ss != nil && ss.PID == cmd.Process.Pid {
			ss.Status = "stopped"
			p.st.Set(ss)
			p.st.Save() //nolint:errcheck
		}
	}()

	return nil
}

func (p *ProcessService) Stop(ctx context.Context, force bool) error {
	ss := p.st.Get(p.cfg.Name)
	if ss == nil || ss.PID == 0 {
		return nil
	}
	if !ss.StartedByDevctl && !force {
		return fmt.Errorf("service %s was not started by devctl; pass --force to stop it", p.cfg.Name)
	}
	if err := killProcess(ss.PID, force); err != nil {
		return fmt.Errorf("stopping %s (pid %d): %w", p.cfg.Name, ss.PID, err)
	}
	p.st.Remove(p.cfg.Name)
	return p.st.Save()
}

func (p *ProcessService) Status(ctx context.Context) (*service.Info, error) {
	ss := p.st.Get(p.cfg.Name)
	info := &service.Info{
		Name:          p.cfg.Name,
		Type:          "process",
		Ports:         p.cfg.Ports,
		CostSensitive: p.cfg.CostSensitive,
	}
	if ss == nil || ss.PID == 0 {
		info.Status = service.StatusStopped
		return info, nil
	}
	info.PID = ss.PID
	if isProcessRunning(ss.PID) {
		info.Status = service.StatusRunning
	} else {
		info.Status = service.StatusStopped
	}
	return info, nil
}

func (p *ProcessService) Logs(ctx context.Context, opts service.LogOptions) error {
	logPath := state.LogFile(p.cfg.Name)
	f, err := os.Open(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no logs found for %s (service may not have been started)", p.cfg.Name)
		}
		return err
	}
	defer f.Close()

	if opts.Lines > 0 && !opts.Follow {
		return tailLines(f, opts.Lines, opts.Out)
	}

	if _, err := io.Copy(opts.Out, f); err != nil {
		return err
	}

	if opts.Follow {
		return followFile(ctx, logPath, opts.Out)
	}
	return nil
}

func (p *ProcessService) HealthCheck(ctx context.Context) error {
	return health.Check(ctx, p.cfg.HealthCheck)
}

// --- helpers ---

func buildEnv(cfg *config.ServiceConfig) []string {
	env := os.Environ()
	if cfg.EnvFile != "" {
		if vars, err := loadEnvFile(cfg.EnvFile); err == nil {
			for k, v := range vars {
				env = append(env, k+"="+v)
			}
		}
	}
	for k, v := range cfg.Env {
		env = append(env, k+"="+v)
	}
	return env
}

func loadEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	vars := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
			vars[key] = val
		}
	}
	return vars, nil
}

func tailLines(f *os.File, n int, out io.Writer) error {
	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	start := 0
	if len(lines) > n {
		start = len(lines) - n
	}
	for _, line := range lines[start:] {
		fmt.Fprintln(out, line)
	}
	return nil
}

func followFile(ctx context.Context, path string, out io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	f.Seek(0, io.SeekEnd)

	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		n, _ := f.Read(buf)
		if n > 0 {
			out.Write(buf[:n]) //nolint:errcheck
		} else {
			time.Sleep(200 * time.Millisecond)
		}
	}
}

func isProcessRunning(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return checkRunning(proc)
}
