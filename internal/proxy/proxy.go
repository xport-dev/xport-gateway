// Package proxy routes public requests to relay upstreams. Routing is
// by first DNS label of the Host header (the session name); the original
// Host header is preserved so the relay can resolve the session.
package proxy

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"xport.dev/gateway/internal/config"
)

// Router picks an upstream per request and proxies to it.
type Router struct {
	cfg     *config.Config
	proxies map[string]*httputil.ReverseProxy
}

// New builds a Router from configuration. Upstream URLs are validated
// eagerly so a bad config fails at startup, not at request time.
func New(cfg *config.Config) (*Router, error) {
	r := &Router{cfg: cfg, proxies: map[string]*httputil.ReverseProxy{}}

	if cfg.Routing.DefaultUpstream != "" {
		if err := r.addUpstream("", cfg.Routing.DefaultUpstream); err != nil {
			return nil, err
		}
	}
	for name, upstream := range cfg.Routing.Table {
		if name == "" {
			return nil, fmt.Errorf("routing table: empty name")
		}
		if err := r.addUpstream(name, upstream); err != nil {
			return nil, fmt.Errorf("routing table entry %q: %w", name, err)
		}
	}
	return r, nil
}

// addUpstream parses upstream and builds a proxy for it. An empty name
// installs the default upstream.
func (r *Router) addUpstream(name, upstream string) error {
	target, err := url.Parse(upstream)
	if err != nil {
		return fmt.Errorf("invalid upstream URL: %w", err)
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return fmt.Errorf("upstream must be http or https, got %q", target.Scheme)
	}
	if target.Host == "" {
		return fmt.Errorf("upstream URL missing host")
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	// NewSingleHostReverseProxy rewrites Host to the target by default;
	// the relay needs the original Host to resolve the session, so
	// restore it after the director ran.
	base := proxy.Director
	proxy.Director = func(req *http.Request) {
		host := req.Host
		base(req)
		req.Host = host
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = fmt.Fprintf(w, `{"error":"upstream unreachable: %s"}`+"\n", err)
	}

	r.proxies[name] = proxy
	return nil
}

// ServeHTTP routes the request to the upstream for its session name and
// proxies it. Names without an upstream entry fall back to the default;
// without a default, the gateway answers 404 (unknown names must not be
// distinguishable from routing misses).
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	name := HostLabel(req.Host)
	p, ok := r.proxies[name]
	if !ok {
		p, ok = r.proxies[""]
	}
	if !ok {
		http.NotFound(w, req)
		return
	}
	p.ServeHTTP(w, req)
}

// HostLabel extracts the first DNS label of a Host header value (the
// session name), stripping any port.
func HostLabel(hostport string) string {
	host := hostport
	if i := strings.LastIndex(hostport, ":"); i > -1 && !strings.Contains(hostport[i:], "]") {
		host = hostport[:i]
	}
	if i := strings.Index(host, "."); i > -1 {
		host = host[:i]
	}
	return strings.ToLower(host)
}
