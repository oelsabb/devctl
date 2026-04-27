package state

import (
	"os"
	"testing"
	"time"
)

func withStateDir(t *testing.T) func() {
	t.Helper()
	orig, _ := os.Getwd()
	dir := t.TempDir()
	os.Chdir(dir)
	return func() { os.Chdir(orig) }
}

func TestNew_Empty(t *testing.T) {
	defer withStateDir(t)()

	st, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Services) != 0 {
		t.Errorf("expected empty services, got %d", len(st.Services))
	}
}

func TestSetAndGet(t *testing.T) {
	defer withStateDir(t)()

	st, _ := New()
	st.Set(&ServiceState{
		Name:            "api",
		Type:            "process",
		Status:          "running",
		PID:             12345,
		StartedAt:       time.Now(),
		StartedByDevctl: true,
	})

	ss := st.Get("api")
	if ss == nil {
		t.Fatal("expected state for api")
	}
	if ss.PID != 12345 {
		t.Errorf("PID = %d, want 12345", ss.PID)
	}
}

func TestSaveAndReload(t *testing.T) {
	defer withStateDir(t)()

	st, _ := New()
	st.Set(&ServiceState{Name: "db", Type: "docker", Status: "running", ContainerID: "abc123", StartedByDevctl: true})
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}

	st2, err := New()
	if err != nil {
		t.Fatal(err)
	}
	ss := st2.Get("db")
	if ss == nil {
		t.Fatal("expected db in reloaded state")
	}
	if ss.ContainerID != "abc123" {
		t.Errorf("ContainerID = %q, want abc123", ss.ContainerID)
	}
}

func TestRemove(t *testing.T) {
	defer withStateDir(t)()

	st, _ := New()
	st.Set(&ServiceState{Name: "api", Type: "process", Status: "running", StartedByDevctl: true})
	st.Remove("api")

	if st.Get("api") != nil {
		t.Error("expected api to be removed")
	}
}

func TestCorruptedState(t *testing.T) {
	defer withStateDir(t)()

	os.MkdirAll(StateDir, 0755)
	os.WriteFile(StateFile, []byte("not valid json {{{"), 0644)

	st, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Services) != 0 {
		t.Error("expected empty state after corruption recovery")
	}
}
