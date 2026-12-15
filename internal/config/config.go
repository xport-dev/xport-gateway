// Package config loads the gateway's YAML configuration with sane
// defaults.
//
// Resolution order (later wins): built-in defaults < config file <
// environment variables (XPORT_GATEWAY_*).
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

// Config is the root of the gateway's YAML configuration file.
type Config struct {
	Server  ServerConfig  `mapstructure:"server"`
	TLS     TLSConfig     `mapstructure:"tls"`
	Routing RoutingConfig `mapstructure:"routing"`
	Logging LoggingConfig `mapstructure:"logging"`
}

// ServerConfig controls the public listener.
type ServerConfig struct {
	Host string `mapstructure:"host"`
	Port int    `mapstructure:"port"`
	// PublicDomain is the primary wildcard domain terminating here, e.g.
	// "xport.sh". Requests whose Host is neither the apex nor a
	// single-level subdomain of PublicDomain or FreeDomain are rejected
	// with 421 Misdirected Request. Only the first label is used for
	// routing; the rest is opaque. Empty disables the check.
	PublicDomain string `mapstructure:"public_domain"`
	// FreeDomain is the secondary wildcard domain (anonymous/free-tier
	// sessions), e.g. "xport.free". Empty serves every request from
	// PublicDomain (self-hosters with one domain).
	FreeDomain string `mapstructure:"free_domain"`
	// BYODHeader is a shared secret between the TLS-terminating edge
	// (nginx) and this gateway: requests carrying a matching
	// X-xPort-Edge-Token header skip the Host allow-list, which is how
	// BYOD custom domains reach the relay. Only meaningful on a
	// loopback/trusted listener — anyone who can reach the gateway
	// directly can forge the header. Empty disables the bypass.
	BYODHeader string `mapstructure:"byod_header"`
}

// TLSConfig controls TLS termination. Empty cert/key means plain HTTP,
// which is intended for development or behind a TLS-terminating proxy.
type TLSConfig struct {
	CertFile string `mapstructure:"cert_file"`
	KeyFile  string `mapstructure:"key_file"`
}

// RoutingConfig maps session names to relay upstreams.
type RoutingConfig struct {
	// DefaultUpstream receives traffic for every name without a more
	// specific entry, e.g. "http://127.0.0.1:8080".
	DefaultUpstream string `mapstructure:"default_upstream"`
	// Table maps a session name to an upstream URL (e.g. persistent
	// aliases like "demo" → a dedicated relay).
	Table map[string]string `mapstructure:"table"`
}

// LoggingConfig controls log output.
type LoggingConfig struct {
	Level string `mapstructure:"level"`
}

// Default returns the built-in configuration.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Host:         "0.0.0.0",
			Port:         443,
			PublicDomain: "xport.sh",
		},
		TLS:     TLSConfig{},
		Routing: RoutingConfig{Table: map[string]string{}},
		Logging: LoggingConfig{Level: "info"},
	}
}

// ErrNoConfigFile is returned by LoadFile when the file does not exist.
var ErrNoConfigFile = errors.New("config file not found")

// Dir returns the directory holding the gateway configuration.
func Dir() string {
	if dir := os.Getenv("XPORT_GATEWAY_CONFIG_DIR"); dir != "" {
		return dir
	}
	return "/etc/xport"
}

// Path returns the expected path of the gateway configuration file.
func Path() string {
	return filepath.Join(Dir(), "gateway.yaml")
}

// Load reads the config file (if present), applies defaults for anything
// not set, and returns the merged result. A missing file is not an error.
func Load() (*Config, error) {
	v := viperFor()
	v.SetConfigFile(Path())
	return load(v)
}

// LoadFile reads an explicit config file. A missing file yields
// ErrNoConfigFile.
func LoadFile(path string) (*Config, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoConfigFile
	}
	v := viperFor()
	v.SetConfigFile(path)
	return load(v)
}

func viperFor() *viper.Viper {
	v := viper.New()
	v.SetEnvPrefix("XPORT_GATEWAY")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	d := Default()
	v.SetDefault("server.host", d.Server.Host)
	v.SetDefault("server.port", d.Server.Port)
	v.SetDefault("server.public_domain", d.Server.PublicDomain)
	v.SetDefault("server.free_domain", d.Server.FreeDomain)
	v.SetDefault("server.byod_header", d.Server.BYODHeader)
	v.SetDefault("tls.cert_file", d.TLS.CertFile)
	v.SetDefault("tls.key_file", d.TLS.KeyFile)
	v.SetDefault("routing.default_upstream", d.Routing.DefaultUpstream)
	v.SetDefault("routing.table", d.Routing.Table)
	v.SetDefault("logging.level", d.Logging.Level)
	return v
}

func load(v *viper.Viper) (*Config, error) {
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if errors.As(err, &notFound) || errors.Is(err, os.ErrNotExist) {
			// No config file: defaults + env only.
		} else {
			return nil, fmt.Errorf("reading config: %w", err)
		}
	}
	cfg := Default()
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if cfg.Routing.Table == nil {
		cfg.Routing.Table = map[string]string{}
	}
	return cfg, nil
}
