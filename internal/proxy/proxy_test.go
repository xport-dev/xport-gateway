package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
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
	router, err := New(cfg)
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
	router, err := New(cfg)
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
	router, err := New(config.Default())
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
	router, err := New(cfg)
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
	if len(body) == 0 {
		t.Error("empty error body")
	}
}

func TestNewRejectsBadUpstream(t *testing.T) {
	for _, upstream := range []string{"ftp://x", "http://", "://bad"} {
		cfg := config.Default()
		cfg.Routing.DefaultUpstream = upstream
		if _, err := New(cfg); err == nil {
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
