package cmd

import (
	"fmt"

	"github.com/devctl/devctl/internal/config"
	"github.com/devctl/devctl/internal/docker"
	"github.com/devctl/devctl/internal/process"
	"github.com/devctl/devctl/internal/remote"
	"github.com/devctl/devctl/internal/service"
	"github.com/devctl/devctl/internal/state"
)

func newService(cfg *config.ServiceConfig, projectName string, st *state.State) (service.Service, error) {
	switch cfg.Type {
	case "docker":
		return docker.New(cfg, projectName, st), nil
	case "process":
		return process.New(cfg, projectName, st), nil
	case "remote":
		return remote.New(cfg, projectName, st), nil
	default:
		return nil, fmt.Errorf("unknown service type %q for service %q", cfg.Type, cfg.Name)
	}
}
