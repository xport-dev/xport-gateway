package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsWhenNoFile(t *testing.T) {
	t.Setenv("XPORT_GATEWAY_CONFIG_DIR", t.TempDir())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Port != 443 {
		t.Errorf("Server.Port = %d, want 443", cfg.Server.Port)
	}
	if cfg.Server.PublicDomain != "xport.sh" {
		t.Errorf("Server.PublicDomain = %q", cfg.Server.PublicDomain)
	}
	if cfg.Routing.DefaultUpstream != "" {
		t.Errorf("Routing.DefaultUpstream = %q, want empty", cfg.Routing.DefaultUpstream)
	}
	if cfg.Logging.Level != "info" {
		t.Errorf("Logging.Level = %q", cfg.Logging.Level)
	}
}

func TestLoadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gateway.yaml")
	content := `
server:
  host: 127.0.0.1
  port: 8443
  public_domain: example.sh
tls:
  cert_file: /etc/xport/gateway.crt
  key_file: /etc/xport/gateway.key
routing:
  default_upstream: http://127.0.0.1:8080
  table:
    demo: http://10.0.0.2:8080
logging:
  level: debug
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if cfg.Server.Port != 8443 || cfg.Server.PublicDomain != "example.sh" {
		t.Errorf("server = %+v", cfg.Server)
	}
	if cfg.TLS.CertFile != "/etc/xport/gateway.crt" {
		t.Errorf("TLS.CertFile = %q", cfg.TLS.CertFile)
	}
	if cfg.Routing.DefaultUpstream != "http://127.0.0.1:8080" {
		t.Errorf("DefaultUpstream = %q", cfg.Routing.DefaultUpstream)
	}
	if cfg.Routing.Table["demo"] != "http://10.0.0.2:8080" {
		t.Errorf("Table[demo] = %q", cfg.Routing.Table["demo"])
	}
}

func TestLoadFileMissing(t *testing.T) {
	_, err := LoadFile(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != ErrNoConfigFile {
		t.Errorf("err = %v, want ErrNoConfigFile", err)
	}
}

func TestEnvOverridesDefault(t *testing.T) {
	t.Setenv("XPORT_GATEWAY_CONFIG_DIR", t.TempDir())
	t.Setenv("XPORT_GATEWAY_SERVER_PORT", "9443")
	t.Setenv("XPORT_GATEWAY_ROUTING_DEFAULT_UPSTREAM", "http://127.0.0.1:9999")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Port != 9443 {
		t.Errorf("Server.Port = %d, want 9443 from env", cfg.Server.Port)
	}
	if cfg.Routing.DefaultUpstream != "http://127.0.0.1:9999" {
		t.Errorf("DefaultUpstream = %q", cfg.Routing.DefaultUpstream)
	}
}

func TestLoadFileInvalidYAML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gateway.yaml")
	if err := os.WriteFile(path, []byte("routing: [unclosed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Error("expected error for invalid YAML, got nil")
	}
}
