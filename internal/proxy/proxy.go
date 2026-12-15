// Package proxy routes public requests to relay upstreams. Routing is
// by first DNS label of the Host header (the session name); the original
// Host header is preserved so the relay can resolve the session.
//
// Requests whose Host does not belong to the configured public_domain
// (the apex or a single-level subdomain of it) are rejected with
// 421 Misdirected Request: they were not meant for this server.
package proxy

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"xport.dev/gateway/internal/config"
)

// Router picks an upstream per request and proxies to it.
type Router struct {
	cfg     *config.Config
	log     *slog.Logger
	proxies map[string]*httputil.ReverseProxy
}

// New builds a Router from configuration. Upstream URLs are validated
// eagerly so a bad config fails at startup, not at request time. A nil
// log falls back to slog.Default().
func New(cfg *config.Config, log *slog.Logger) (*Router, error) {
	if log == nil {
		log = slog.Default()
	}
	r := &Router{cfg: cfg, log: log, proxies: map[string]*httputil.ReverseProxy{}}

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
	// Internal dial errors must not leak to public clients: log the
	// detail server-side and answer with a generic 502.
	proxy.ErrorHandler = func(w http.ResponseWriter, req *http.Request, err error) {
		r.log.Warn("upstream unreachable",
			"host", req.Host,
			"upstream", target.Host,
			"err", err,
		)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = fmt.Fprintln(w, `{"error":"Bad Gateway"}`)
	}

	r.proxies[name] = proxy
	return nil
}

// ServeHTTP rejects Hosts outside the configured public domains with
// 421 Misdirected Request — unless the request carries the BYOD edge
// token (added by the nginx vhost for verified custom domains) — then
// routes the request to the upstream for its session name. Names without
// an upstream entry fall back to the default; without a default, the
// gateway answers 404 (unknown names must not be distinguishable from
// routing misses).
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	domains := []string{r.cfg.Server.PublicDomain, r.cfg.Server.FreeDomain}
	if !r.byodAuthorized(req) && !hostAllowed(req.Host, domains...) {
		r.log.Warn("rejected misdirected request", "host", req.Host)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusMisdirectedRequest)
		_, _ = fmt.Fprintln(w, `{"error":"Misdirected Request"}`)
		return
	}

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

// byodAuthorized reports whether the request presents the shared edge
// token that nginx adds for BYOD vhosts. The gateway only listens on a
// loopback/trusted address, so possession of the token is a stand-in
// for "the edge already validated this Host".
func (r *Router) byodAuthorized(req *http.Request) bool {
	token := r.cfg.Server.BYODHeader

	return token != "" && req.Header.Get("X-xPort-Edge-Token") == token
}

// hostAllowed reports whether hostport belongs to one of the domains:
// the exact apex (case-insensitive) or any single-level subdomain of
// it. When every configured domain is empty the check is disabled
// (self-hosters serving any Host).
func hostAllowed(hostport string, domains ...string) bool {
	host := strings.ToLower(hostOnly(hostport))
	configured := false
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimSuffix(domain, "."))
		if domain == "" {
			continue
		}
		configured = true
		if host == domain {
			return true
		}
		rest := strings.TrimSuffix(host, "."+domain)
		if rest != host && rest != "" && !strings.Contains(rest, ".") {
			return true
		}
	}
	return !configured
}

// hostOnly strips any port from a Host header value.
func hostOnly(hostport string) string {
	if i := strings.LastIndex(hostport, ":"); i > -1 && !strings.Contains(hostport[i:], "]") {
		return hostport[:i]
	}
	return hostport
}

// HostLabel extracts the first DNS label of a Host header value (the
// session name), stripping any port.
func HostLabel(hostport string) string {
	host := hostOnly(hostport)
	if i := strings.Index(host, "."); i > -1 {
		host = host[:i]
	}
	return strings.ToLower(host)
}
