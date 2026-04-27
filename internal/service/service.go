package service

import (
	"context"
	"io"
)

type Status string

const (
	StatusRunning   Status = "running"
	StatusStopped   Status = "stopped"
	StatusUnhealthy Status = "unhealthy"
	StatusUnknown   Status = "unknown"
	StatusStarting  Status = "starting"
)

// Info holds the observable runtime state of a service.
type Info struct {
	Name          string
	Type          string
	Status        Status
	PID           int
	ContainerID   string
	Ports         []string
	URL           string
	HealthOK      bool
	HealthMsg     string
	CostSensitive bool
}

// LogOptions configures log streaming.
type LogOptions struct {
	Follow bool
	Lines  int
	Out    io.Writer
}

// Service is the common interface for all service types.
type Service interface {
	Name() string
	Start(ctx context.Context) error
	Stop(ctx context.Context, force bool) error
	Status(ctx context.Context) (*Info, error)
	Logs(ctx context.Context, opts LogOptions) error
	HealthCheck(ctx context.Context) error
}
