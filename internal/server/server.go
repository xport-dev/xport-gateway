// Package server implements the gateway's public HTTP listener: health
// endpoint, routing proxy, optional TLS, graceful shutdown.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"xport.dev/gateway/internal/config"
	"xport.dev/gateway/internal/proxy"
)

// Server wraps the gateway's HTTP listener.
type Server struct {
	cfg *config.Config
	log *slog.Logger
	srv *http.Server
	mu  sync.Mutex
	ln  net.Listener
}

// New builds a Server from configuration. It does not start listening.
func New(cfg *config.Config, log *slog.Logger) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	router, err := proxy.New(cfg, log)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthHandler)
	mux.Handle("/", router)

	return &Server{
		cfg: cfg,
		log: log,
		srv: &http.Server{
			// ReadHeaderTimeout protects the public edge from
			// slowloris-style header trickling; IdleTimeout reaps quiet
			// keep-alive connections. ReadTimeout and WriteTimeout stay
			// unset on purpose, matching the relay behind us: they bound
			// the whole body, so they cut off large uploads, long
			// downloads and SSE streams that tunnels carry legitimately.
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    1 << 20, // 1 MiB
			Handler:           mux,
		},
	}, nil
}

// Addr returns the address the server is listening on once started.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// ListenAndServe binds the configured address and serves until Shutdown
// is called or the context is cancelled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.cfg.Server.Host, s.cfg.Server.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", addr, err)
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	s.log.Info("gateway listening", "addr", ln.Addr().String(), "tls", s.cfg.TLS.CertFile != "")

	errCh := make(chan error, 1)
	go func() {
		if s.cfg.TLS.CertFile != "" {
			errCh <- s.srv.ServeTLS(ln, s.cfg.TLS.CertFile, s.cfg.TLS.KeyFile)
		} else {
			errCh <- s.srv.Serve(ln)
		}
	}()

	select {
	case <-ctx.Done():
		return s.Shutdown(context.Background())
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return fmt.Errorf("serving: %w", err)
	}
}

// Shutdown gracefully stops the server, waiting for in-flight requests.
func (s *Server) Shutdown(ctx context.Context) error {
	s.log.Info("gateway shutting down")
	return s.srv.Shutdown(ctx)
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
}
