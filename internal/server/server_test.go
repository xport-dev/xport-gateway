package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"xport.dev/gateway/internal/config"
)

func startServer(t *testing.T, cfg *config.Config) *Server {
	t.Helper()
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = 0
	srv, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe(context.Background()) }()

	deadline := time.Now().Add(2 * time.Second)
	for srv.Addr() == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if srv.Addr() == "" {
		t.Fatal("server did not start listening")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		<-errCh
	})
	return srv
}

func TestHealthOK(t *testing.T) {
	srv := startServer(t, config.Default())

	resp, err := http.Get(fmt.Sprintf("http://%s/healthz", srv.Addr()))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `"status":"ok"`) {
		t.Errorf("body = %s", body)
	}
}

func TestEndToEndThroughGateway(t *testing.T) {
	// Upstream acts as the relay: it cares about the Host header.
	var gotHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		_, _ = w.Write([]byte("relayed"))
	}))
	defer upstream.Close()

	cfg := config.Default()
	cfg.Routing.DefaultUpstream = upstream.URL
	srv := startServer(t, cfg)

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("http://%s/", srv.Addr()), nil)
	req.Host = "k7fz2.xport.sh"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "relayed" {
		t.Errorf("body = %q", body)
	}
	if gotHost != "k7fz2.xport.sh" {
		t.Errorf("upstream Host = %q, want original preserved", gotHost)
	}
}

func TestNewFailsOnBadRouting(t *testing.T) {
	cfg := config.Default()
	cfg.Routing.DefaultUpstream = "not-a-url"
	if _, err := New(cfg, nil); err == nil {
		t.Error("expected error for bad upstream, got nil")
	}
}
