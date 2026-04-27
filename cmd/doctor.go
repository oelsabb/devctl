package cmd

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/ui"
)

func newDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Validate the local environment",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDoctor()
		},
	}
}

type checkResult struct {
	name    string
	ok      bool
	message string
}

func runDoctor() error {
	var results []checkResult

	// Load config if it exists.
	cfg, cfgErr := config.Load(cfgFile)

	// Config file present.
	if cfgErr != nil {
		results = append(results, checkResult{"Config file", false, cfgErr.Error()})
	} else {
		results = append(results, checkResult{"Config file", true, cfgFile + " found"})

		// Validate config.
		if errs := cfg.Validate(); len(errs) > 0 {
			msgs := make([]string, len(errs))
			for i, e := range errs {
				msgs[i] = e.Error()
			}
			results = append(results, checkResult{"Config valid", false, strings.Join(msgs, "; ")})
		} else {
			results = append(results, checkResult{"Config valid", true, ""})
		}
	}

	// Docker checks.
	results = append(results, checkBinary("docker"))
	if hasBinary("docker") {
		if err := exec.Command("docker", "info").Run(); err != nil {
			results = append(results, checkResult{"Docker daemon", false, "not running or not accessible"})
		} else {
			results = append(results, checkResult{"Docker daemon", true, "running"})
		}
	}

	// Common binaries.
	for _, bin := range []string{"git", "npm", "python3", "python", "node"} {
		if hasBinary(bin) {
			out, _ := exec.Command(bin, "--version").Output()
			ver := strings.TrimSpace(string(out))
			if len(ver) > 40 {
				ver = ver[:40]
			}
			results = append(results, checkResult{bin, true, ver})
		}
	}

	// AWS CLI check (if any remote services configured).
	if cfg != nil {
		for _, svc := range cfg.Services {
			if svc.Type == "remote" && svc.Provider == "aws" {
				results = append(results, checkBinary("aws"))
				if hasBinary("aws") {
					if err := exec.Command("aws", "sts", "get-caller-identity").Run(); err != nil {
						results = append(results, checkResult{"AWS credentials", false, "not configured or expired"})
					} else {
						results = append(results, checkResult{"AWS credentials", true, "configured"})
					}
				}
				break
			}
		}
	}

	// Port availability.
	if cfg != nil {
		for name, svc := range cfg.Services {
			for _, portMapping := range svc.Ports {
				parts := strings.Split(portMapping, ":")
				port := parts[0]
				if isPortInUse(port) {
					results = append(results, checkResult{
						fmt.Sprintf("Port %s (%s)", port, name), false, "already in use",
					})
				} else {
					results = append(results, checkResult{
						fmt.Sprintf("Port %s (%s)", port, name), true, "available",
					})
				}
			}
		}
	}

	// Env files.
	if cfg != nil {
		for name, svc := range cfg.Services {
			if svc.EnvFile != "" {
				if _, err := os.Stat(svc.EnvFile); err != nil {
					results = append(results, checkResult{
						fmt.Sprintf("env_file (%s)", name), false,
						fmt.Sprintf("%s not found", svc.EnvFile),
					})
				} else {
					results = append(results, checkResult{
						fmt.Sprintf("env_file (%s)", name), true, svc.EnvFile,
					})
				}
			}
		}
	}

	// Print results.
	ui.Header("devctl doctor")
	pass, fail := 0, 0
	for _, r := range results {
		if r.ok {
			pass++
			msg := r.name
			if r.message != "" {
				msg += "  " + ui.Dim(r.message)
			}
			ui.Success(msg)
		} else {
			fail++
			ui.Error("%s: %s", r.name, r.message)
		}
	}

	fmt.Println()
	if fail == 0 {
		ui.Success("All checks passed (%d/%d)", pass, pass+fail)
		return nil
	}
	ui.Warn("%d check(s) passed, %d failed", pass, fail)
	return fmt.Errorf("%d doctor check(s) failed", fail)
}

func checkBinary(name string) checkResult {
	if hasBinary(name) {
		path, _ := exec.LookPath(name)
		return checkResult{name, true, path}
	}
	return checkResult{name, false, "not found in PATH"}
}

func hasBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// isPortAvailable returns true if the port is free.
func isPortAvailable(port string) bool {
	ln, err := net.Listen("tcp", "localhost:"+port)
	if err != nil {
		return false
	}
	ln.Close()
	return true
}
