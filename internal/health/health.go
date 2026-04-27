package health

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/devctl/devctl/internal/config"
)

// Check polls the health check until it passes or the context deadline is reached.
func Check(ctx context.Context, hc *config.HealthCheckConfig) error {
	if hc == nil {
		return nil
	}

	interval := time.Duration(hc.IntervalSeconds) * time.Second
	timeout := time.Duration(hc.TimeoutSeconds) * time.Second
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	deadline := time.Now().Add(timeout)
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	var lastErr error
	for {
		lastErr = Once(ctx, hc)
		if lastErr == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out after %v: %w", timeout, lastErr)
		case <-time.After(interval):
		}
	}
}

// Once runs the health check exactly once.
func Once(ctx context.Context, hc *config.HealthCheckConfig) error {
	switch hc.Type {
	case "tcp":
		return checkTCP(ctx, hc.Host, hc.Port)
	case "http":
		return checkHTTP(ctx, hc.URL)
	case "command":
		return checkCommand(ctx, hc.Command)
	default:
		return fmt.Errorf("unknown health check type: %s", hc.Type)
	}
}

func checkTCP(ctx context.Context, host string, port int) error {
	if host == "" {
		host = "localhost"
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	d := &net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("tcp %s: %w", addr, err)
	}
	conn.Close()
	return nil
}

func checkHTTP(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return nil
}

func checkCommand(ctx context.Context, command string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("command %q: %w\n%s", command, err, strings.TrimSpace(string(out)))
	}
	return nil
}
