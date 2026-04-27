package health

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/devctl/devctl/internal/config"
)

func TestCheckTCP_Success(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	hc := &config.HealthCheckConfig{
		Type:            "tcp",
		Host:            "127.0.0.1",
		Port:            port,
		IntervalSeconds: 1,
		TimeoutSeconds:  3,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := Check(ctx, hc); err != nil {
		t.Errorf("expected success, got: %v", err)
	}
}

func TestCheckTCP_Failure(t *testing.T) {
	hc := &config.HealthCheckConfig{
		Type:            "tcp",
		Host:            "127.0.0.1",
		Port:            19999, // hopefully not in use
		IntervalSeconds: 1,
		TimeoutSeconds:  2,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	if err := Check(ctx, hc); err == nil {
		t.Error("expected failure for closed port")
	}
}

func TestCheckHTTP_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	hc := &config.HealthCheckConfig{
		Type:            "http",
		URL:             srv.URL,
		IntervalSeconds: 1,
		TimeoutSeconds:  5,
	}
	if err := Check(context.Background(), hc); err != nil {
		t.Errorf("expected success, got: %v", err)
	}
}

func TestCheckHTTP_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	hc := &config.HealthCheckConfig{
		Type:            "http",
		URL:             srv.URL,
		IntervalSeconds: 1,
		TimeoutSeconds:  2,
	}
	if err := Check(context.Background(), hc); err == nil {
		t.Error("expected failure for 500 response")
	}
}

func TestCheck_Nil(t *testing.T) {
	if err := Check(context.Background(), nil); err != nil {
		t.Errorf("nil healthcheck should always pass, got: %v", err)
	}
}
