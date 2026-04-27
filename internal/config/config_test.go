package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "devctl.yml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad_Basic(t *testing.T) {
	path := writeTemp(t, `
project: my-app
services:
  postgres:
    type: docker
    image: postgres:16
    ports:
      - "5432:5432"
    healthcheck:
      type: tcp
      port: 5432
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if cfg.Project != "my-app" {
		t.Errorf("project = %q, want my-app", cfg.Project)
	}
	if len(cfg.Services) != 1 {
		t.Errorf("services count = %d, want 1", len(cfg.Services))
	}
	pg := cfg.Services["postgres"]
	if pg.Name != "postgres" {
		t.Errorf("name = %q, want postgres", pg.Name)
	}
	if pg.HealthCheck.IntervalSeconds != 2 {
		t.Errorf("interval default = %d, want 2", pg.HealthCheck.IntervalSeconds)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := Load("/nonexistent/devctl.yml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoad_InvalidYAML(t *testing.T) {
	path := writeTemp(t, "project: [invalid yaml: {")
	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestValidate_OK(t *testing.T) {
	path := writeTemp(t, `
project: test
services:
  db:
    type: docker
    image: postgres:16
  api:
    type: process
    command: go run .
    depends_on:
      - db
`)
	cfg, _ := Load(path)
	errs := cfg.Validate()
	if len(errs) != 0 {
		t.Errorf("unexpected errors: %v", errs)
	}
}

func TestValidate_MissingProject(t *testing.T) {
	path := writeTemp(t, `
services:
  db:
    type: docker
    image: postgres:16
`)
	cfg, _ := Load(path)
	errs := cfg.Validate()
	if len(errs) == 0 {
		t.Error("expected error for missing project name")
	}
}

func TestValidate_UnknownDependency(t *testing.T) {
	path := writeTemp(t, `
project: test
services:
  api:
    type: process
    command: go run .
    depends_on:
      - nonexistent
`)
	cfg, _ := Load(path)
	errs := cfg.Validate()
	if len(errs) == 0 {
		t.Error("expected error for unknown dependency")
	}
}

func TestValidate_MissingImage(t *testing.T) {
	path := writeTemp(t, `
project: test
services:
  db:
    type: docker
`)
	cfg, _ := Load(path)
	errs := cfg.Validate()
	if len(errs) == 0 {
		t.Error("expected error for missing docker image")
	}
}

func TestGetWithDeps(t *testing.T) {
	path := writeTemp(t, `
project: test
services:
  db:
    type: docker
    image: postgres:16
  redis:
    type: docker
    image: redis:7
  api:
    type: process
    command: go run .
    depends_on:
      - db
      - redis
`)
	cfg, _ := Load(path)
	deps, err := cfg.GetWithDeps("api")
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 3 {
		t.Errorf("deps count = %d, want 3", len(deps))
	}
	// api must come last
	if deps[len(deps)-1] != "api" {
		t.Errorf("last dep = %q, want api", deps[len(deps)-1])
	}
}
