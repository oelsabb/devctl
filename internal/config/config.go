package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

const DefaultConfigFile = "devctl.yml"

type Config struct {
	Project  string                    `yaml:"project"`
	Services map[string]*ServiceConfig `yaml:"services"`
}

type ServiceConfig struct {
	Name          string            `yaml:"-"`
	Type          string            `yaml:"type"`
	Image         string            `yaml:"image,omitempty"`
	Command       string            `yaml:"command,omitempty"`
	CWD           string            `yaml:"cwd,omitempty"`
	Ports         []string          `yaml:"ports,omitempty"`
	Env           map[string]string `yaml:"env,omitempty"`
	EnvFile       string            `yaml:"env_file,omitempty"`
	DependsOn     []string          `yaml:"depends_on,omitempty"`
	HealthCheck   *HealthCheckConfig `yaml:"healthcheck,omitempty"`
	Stop          *StopConfig        `yaml:"stop,omitempty"`
	Provider      string            `yaml:"provider,omitempty"`
	InstanceID    string            `yaml:"instance_id,omitempty"`
	Region        string            `yaml:"region,omitempty"`
	Start         *CommandConfig    `yaml:"start,omitempty"`
	CostSensitive bool              `yaml:"cost_sensitive,omitempty"`
	AutoStop      bool              `yaml:"auto_stop,omitempty"`
}

type HealthCheckConfig struct {
	Type            string `yaml:"type"`
	Host            string `yaml:"host,omitempty"`
	Port            int    `yaml:"port,omitempty"`
	URL             string `yaml:"url,omitempty"`
	Command         string `yaml:"command,omitempty"`
	IntervalSeconds int    `yaml:"interval_seconds,omitempty"`
	TimeoutSeconds  int    `yaml:"timeout_seconds,omitempty"`
}

type StopConfig struct {
	Strategy string `yaml:"strategy,omitempty"`
	Command  string `yaml:"command,omitempty"`
}

type CommandConfig struct {
	Command string `yaml:"command"`
}

func Load(configPath string) (*Config, error) {
	if configPath == "" {
		configPath = DefaultConfigFile
	}
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil, fmt.Errorf("resolving config path: %w", err)
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("config file not found: %s\nRun 'devctl init' to create one", absPath)
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if cfg.Services == nil {
		cfg.Services = make(map[string]*ServiceConfig)
	}
	for name, svc := range cfg.Services {
		svc.Name = name
		applyDefaults(svc)
	}
	return &cfg, nil
}

func applyDefaults(svc *ServiceConfig) {
	if svc.HealthCheck == nil {
		return
	}
	if svc.HealthCheck.IntervalSeconds == 0 {
		svc.HealthCheck.IntervalSeconds = 2
	}
	if svc.HealthCheck.TimeoutSeconds == 0 {
		svc.HealthCheck.TimeoutSeconds = 30
	}
}

func (c *Config) Validate() []error {
	var errs []error
	if c.Project == "" {
		errs = append(errs, fmt.Errorf("project name is required"))
	}
	for name, svc := range c.Services {
		errs = append(errs, validateService(name, svc, c.Services)...)
	}
	return errs
}

func validateService(name string, svc *ServiceConfig, all map[string]*ServiceConfig) []error {
	var errs []error
	switch svc.Type {
	case "":
		errs = append(errs, fmt.Errorf("service %q: type is required", name))
	case "docker":
		if svc.Image == "" {
			errs = append(errs, fmt.Errorf("service %q: image required for docker type", name))
		}
	case "process":
		if svc.Command == "" {
			errs = append(errs, fmt.Errorf("service %q: command required for process type", name))
		}
	case "remote":
		if svc.Start == nil || svc.Start.Command == "" {
			errs = append(errs, fmt.Errorf("service %q: start.command required for remote type", name))
		}
	default:
		errs = append(errs, fmt.Errorf("service %q: unknown type %q (valid: docker, process, remote)", name, svc.Type))
	}
	for _, dep := range svc.DependsOn {
		if _, ok := all[dep]; !ok {
			errs = append(errs, fmt.Errorf("service %q: depends_on unknown service %q", name, dep))
		}
	}
	if svc.HealthCheck != nil {
		errs = append(errs, validateHC(name, svc.HealthCheck)...)
	}
	return errs
}

func validateHC(svc string, hc *HealthCheckConfig) []error {
	var errs []error
	switch hc.Type {
	case "tcp":
		if hc.Port == 0 {
			errs = append(errs, fmt.Errorf("service %q: healthcheck tcp requires port", svc))
		}
	case "http":
		if hc.URL == "" {
			errs = append(errs, fmt.Errorf("service %q: healthcheck http requires url", svc))
		}
	case "command":
		if hc.Command == "" {
			errs = append(errs, fmt.Errorf("service %q: healthcheck command requires command", svc))
		}
	case "":
		errs = append(errs, fmt.Errorf("service %q: healthcheck type is required", svc))
	default:
		errs = append(errs, fmt.Errorf("service %q: unknown healthcheck type %q", svc, hc.Type))
	}
	return errs
}

func (c *Config) GetServiceNames() []string {
	names := make([]string, 0, len(c.Services))
	for name := range c.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// GetWithDeps returns the named service and all transitive deps, in dependency order.
func (c *Config) GetWithDeps(name string) ([]string, error) {
	if _, ok := c.Services[name]; !ok {
		return nil, fmt.Errorf("service %q not found in config", name)
	}
	visited := make(map[string]bool)
	var result []string
	var walk func(n string)
	walk = func(n string) {
		if visited[n] {
			return
		}
		visited[n] = true
		for _, dep := range c.Services[n].DependsOn {
			walk(dep)
		}
		result = append(result, n)
	}
	walk(name)
	return result, nil
}
