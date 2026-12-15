package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xport.dev/gateway/internal/config"
)

// fakeRelay stands in for a relay: it records what it received.
type fakeRelay struct {
	srv     *httptest.Server
	gotHost chan string
	gotPath chan string
}

func newFakeRelay(t *testing.T) *fakeRelay {
	t.Helper()
	f := &fakeRelay{gotHost: make(chan string, 1), gotPath: make(chan string, 1)}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.gotHost <- r.Host
		f.gotPath <- r.URL.Path
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func TestProxiesToDefaultUpstream(t *testing.T) {
	relay := newFakeRelay(t)

	cfg := config.Default()
	cfg.Routing.DefaultUpstream = relay.srv.URL
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	req, _ := http.NewRequest(http.MethodGet, gw.URL+"/some/path", nil)
	req.Host = "k7fz2.xport.sh"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if got := <-relay.gotHost; got != "k7fz2.xport.sh" {
		t.Errorf("upstream saw Host = %q, want original %q", got, "k7fz2.xport.sh")
	}
	if got := <-relay.gotPath; got != "/some/path" {
		t.Errorf("upstream saw path = %q", got)
	}
}

func TestTableEntryWinsOverDefault(t *testing.T) {
	def := newFakeRelay(t)
	dedicated := newFakeRelay(t)

	cfg := config.Default()
	cfg.Routing.DefaultUpstream = def.srv.URL
	cfg.Routing.Table = map[string]string{"demo": dedicated.srv.URL}
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	get := func(host string) {
		req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	get("demo.xport.sh")
	if got := <-dedicated.gotHost; got != "demo.xport.sh" {
		t.Errorf("dedicated upstream saw Host = %q", got)
	}

	get("random.xport.sh")
	if got := <-def.gotHost; got != "random.xport.sh" {
		t.Errorf("default upstream saw Host = %q", got)
	}
}

func TestNoUpstream404(t *testing.T) {
	router, err := New(config.Default(), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
	req.Host = "anything.xport.sh"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}

func TestUpstreamUnreachable502(t *testing.T) {
	cfg := config.Default()
	cfg.Routing.DefaultUpstream = "http://127.0.0.1:1"
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
	req.Host = "k7fz2.xport.sh"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "{\"error\":\"Bad Gateway\"}\n" {
		t.Errorf("body = %q, want generic error", body)
	}
	for _, leak := range []string{"dial", "127.0.0.1", "connection refused"} {
		if strings.Contains(string(body), leak) {
			t.Errorf("body leaks internal detail %q: %q", leak, body)
		}
	}
}

func TestForeignHostRejected421(t *testing.T) {
	relay := newFakeRelay(t)
	cfg := config.Default()
	cfg.Routing.DefaultUpstream = relay.srv.URL
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	get := func(host string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	for _, host := range []string{"evil.example.com", "notxport.sh", "a.b.xport.sh", "xport.sh.evil.com"} {
		resp := get(host)
		resp.Body.Close()
		if resp.StatusCode != http.StatusMisdirectedRequest {
			t.Errorf("host %q: status = %d, want 421", host, resp.StatusCode)
		}
	}

	// The apex itself and single-level subdomains stay reachable, and
	// the Host header must arrive at the relay intact.
	for _, host := range []string{"xport.sh", "k7fz2.xport.sh", "DEMO.XPORT.SH"} {
		resp := get(host)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("host %q: status = %d, want 200", host, resp.StatusCode)
		}
		if got := <-relay.gotHost; !strings.EqualFold(got, host) {
			t.Errorf("upstream saw Host = %q, want original %q", got, host)
		}
		<-relay.gotPath
	}
}

func TestByodEdgeTokenBypassesHostCheck(t *testing.T) {
	relay := newFakeRelay(t)
	cfg := config.Default()
	cfg.Server.BYODHeader = "edge-secret"
	cfg.Routing.DefaultUpstream = relay.srv.URL
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	get := func(host, token string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
		req.Host = host
		if token != "" {
			req.Header.Set("X-xPort-Edge-Token", token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// A verified BYOD custom domain passes when the edge token matches…
	resp := get("share.acme.com", "edge-secret")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("token host: status = %d, want 200", resp.StatusCode)
	}
	if got := <-relay.gotHost; got != "share.acme.com" {
		t.Errorf("upstream saw Host = %q, want original", got)
	}
	<-relay.gotPath

	// …without the token or with a wrong one it stays a misdirected request.
	for _, token := range []string{"", "wrong"} {
		resp := get("share.acme.com", token)
		resp.Body.Close()
		if resp.StatusCode != http.StatusMisdirectedRequest {
			t.Errorf("token %q: status = %d, want 421", token, resp.StatusCode)
		}
	}
}

func TestByodBypassDisabledWithoutHeaderConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Routing.DefaultUpstream = "http://127.0.0.1:1" // unreachable; only the status matters
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
	req.Host = "share.acme.com"
	req.Header.Set("X-xPort-Edge-Token", "forged")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("status = %d, want 421 with unset byod_header", resp.StatusCode)
	}
}

func TestEmptyPublicDomainSkipsCheck(t *testing.T) {
	cfg := config.Default()
	cfg.Server.PublicDomain = ""
	cfg.Routing.DefaultUpstream = "http://127.0.0.1:1" // unreachable; only the status matters
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
	req.Host = "anything.example.com"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusMisdirectedRequest {
		t.Error("421 with empty public_domain, want check disabled")
	}
}

func TestHostAllowed(t *testing.T) {
	cases := []struct {
		host, domain string
		want         bool
	}{
		{"xport.sh", "xport.sh", true},
		{"k7fz2.xport.sh", "xport.sh", true},
		{"k7fz2.xport.sh:443", "xport.sh", true},
		{"DEMO.XPORT.SH", "xport.sh", true},
		{"evil.example.com", "xport.sh", false},
		{"notxport.sh", "xport.sh", false},
		{"a.b.xport.sh", "xport.sh", false},
		{"xport.sh.evil.com", "xport.sh", false},
		{"anything.example.com", "", true},
	}
	for _, c := range cases {
		if got := hostAllowed(c.host, c.domain); got != c.want {
			t.Errorf("hostAllowed(%q, %q) = %v, want %v", c.host, c.domain, got, c.want)
		}
	}
}

func TestHostAllowedMultipleDomains(t *testing.T) {
	// The hosted gateway terminates both xport.sh (paid/vanity) and
	// xport.free (anonymous/free-tier) — the relay's free_base twin.
	for host, want := range map[string]bool{
		"demo.xport.sh":     true,
		"demo.xport.free":   true,
		"xport.sh":          true,
		"xport.free":        true,
		"a.b.xport.free":    false, // second-level is never a session host
		"notxport.free":     false,
		"evil.example.com":  false,
	} {
		if got := hostAllowed(host, "xport.sh", "xport.free"); got != want {
			t.Errorf("hostAllowed(%q, xport.sh+xport.free) = %v, want %v", host, got, want)
		}
	}
	// All-empty domains keep the check disabled (self-hosters).
	if !hostAllowed("anything.example.com", "", "") {
		t.Error("all-empty domains must disable the check")
	}
}

func TestFreeDomainRoutedToUpstream(t *testing.T) {
	cfg := config.Default()
	cfg.Server.PublicDomain = "xport.sh"
	cfg.Server.FreeDomain = "xport.free"
	relay := newFakeRelay(t)
	cfg.Routing.DefaultUpstream = relay.srv.URL
	router, err := New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	gw := httptest.NewServer(router)
	defer gw.Close()

	req, _ := http.NewRequest(http.MethodGet, gw.URL+"/", nil)
	req.Host = "k7fz2.xport.free"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 for a free-domain host", resp.StatusCode)
	}
	if got := <-relay.gotHost; !strings.EqualFold(got, "k7fz2.xport.free") {
		t.Errorf("upstream saw Host = %q, want original", got)
	}
	<-relay.gotPath
}

func TestNewRejectsBadUpstream(t *testing.T) {
	for _, upstream := range []string{"ftp://x", "http://", "://bad"} {
		cfg := config.Default()
		cfg.Routing.DefaultUpstream = upstream
		if _, err := New(cfg, nil); err == nil {
			t.Errorf("upstream %q: expected error, got nil", upstream)
		}
	}
}

func TestHostLabel(t *testing.T) {
	cases := map[string]string{
		"k7fz2.xport.sh":    "k7fz2",
		"demo.xport.sh:443": "demo",
		"DEMO.XPORT.SH":     "demo",
		"localhost:8080":    "localhost",
		"[::1]:8080":        "[::1]",
		"a.b.c.d":           "a",
		"onlylabel":         "onlylabel",
	}
	for in, want := range cases {
		if got := HostLabel(in); got != want {
			t.Errorf("HostLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
