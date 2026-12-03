package outbound

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// fakeNet answers names from a table, counting lookups, and dials every
// address to one test server, recording the addresses dialled.
type fakeNet struct {
	mu      sync.Mutex
	names   map[string][]netip.Addr
	lookups int
	dialled []string
	server  string // the test server's host:port
	// rebind is what the name resolves to after its first lookup.
	rebind []netip.Addr
}

func (f *fakeNet) lookup(_ context.Context, host string) ([]netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	if f.lookups > 1 && f.rebind != nil {
		return f.rebind, nil
	}
	a, ok := f.names[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	return a, nil
}

func (f *fakeNet) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if _, perr := netip.ParseAddr(host); perr != nil {
		// A name: the dialler resolves it again, as Go's own would.
		as, err := f.lookup(ctx, host)
		if err != nil {
			return nil, err
		}
		host = as[0].String()
	}
	f.mu.Lock()
	f.dialled = append(f.dialled, host)
	f.mu.Unlock()
	c, err := (&net.Dialer{}).DialContext(ctx, network, f.server)
	if err != nil {
		return nil, err
	}
	// The connection reads as made to the address dialled, as it would
	// on the network the table stands for.
	a := netip.MustParseAddr(host)
	return remoteConn{Conn: c, remote: &net.TCPAddr{IP: a.AsSlice(), Port: 80}}, nil
}

// remoteConn is a connection whose far end reads as remote.
type remoteConn struct {
	net.Conn
	remote net.Addr
}

func (c remoteConn) RemoteAddr() net.Addr { return c.remote }

func newFake(t *testing.T, h http.Handler) *fakeNet {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return &fakeNet{names: map[string][]netip.Addr{}, server: u.Host}
}

func ok200(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") }

func get(t *testing.T, rt http.RoundTripper, rawURL string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := rt.RoundTrip(req)
	if err == nil {
		t.Cleanup(func() { res.Body.Close() })
	}
	return res, err
}

func mustPrefix(s string) netip.Prefix { return netip.MustParsePrefix(s) }

// TestOutboundPolicy (slice 4 plan, section 4; appendix G10; ruling 25):
// the client reaches only allow-listed hosts; resolves each name once and
// connects to the address it checked; refuses a loopback, link-local,
// private or own address until the operator lists its range, a configured
// endpoint not excepted; refuses the cloud metadata address unless
// metadata credentials are on; and passes on no redirect to another host.
func TestOutboundPolicy(t *testing.T) {
	public := netip.MustParseAddr("203.0.113.7")
	t.Run("allowlist", func(t *testing.T) {
		f := newFake(t, http.HandlerFunc(ok200))
		f.names["store.example.org"] = []netip.Addr{public}
		f.names["other.example.org"] = []netip.Addr{public}
		rt := newTransport(Policy{Hosts: []string{"store.example.org"}}, f.lookup, f.dial, func() []netip.Addr { return nil })
		if res, err := get(t, rt, "http://store.example.org/bucket/key"); err != nil || res.StatusCode != 200 {
			t.Fatalf("an allow-listed host: %v", err)
		}
		if _, err := get(t, rt, "http://other.example.org/"); !errors.Is(err, ErrHost) {
			t.Errorf("a host off the list: %v, want ErrHost", err)
		}
		if _, err := get(t, rt, "ftp://store.example.org/"); !errors.Is(err, ErrHost) {
			t.Errorf("a scheme other than http and https: %v", err)
		}
	})
	t.Run("private_range", func(t *testing.T) {
		f := newFake(t, http.HandlerFunc(ok200))
		f.names["store.example.org"] = []netip.Addr{netip.MustParseAddr("10.0.0.5")}
		f.names["loop.example.org"] = []netip.Addr{netip.MustParseAddr("127.0.0.1")}
		f.names["link.example.org"] = []netip.Addr{netip.MustParseAddr("fe80::1")}
		f.names["ula.example.org"] = []netip.Addr{netip.MustParseAddr("fd12:3456::1")}
		f.names["own.example.org"] = []netip.Addr{netip.MustParseAddr("198.51.100.20")}
		own := func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("198.51.100.20")} }
		hosts := []string{"store.example.org", "loop.example.org", "link.example.org", "ula.example.org", "own.example.org"}
		rt := newTransport(Policy{Hosts: hosts}, f.lookup, f.dial, own)
		for _, h := range hosts {
			if _, err := get(t, rt, "http://"+h+"/"); !errors.Is(err, ErrAddress) {
				t.Errorf("%s with no range listed: %v, want ErrAddress", h, err)
			}
		}
		if len(f.dialled) != 0 {
			t.Errorf("dialled %v before any range was listed", f.dialled)
		}
		rt = newTransport(Policy{Hosts: hosts, Allow: []netip.Prefix{mustPrefix("10.0.0.0/8"), mustPrefix("127.0.0.0/8")}}, f.lookup, f.dial, own)
		for _, h := range []string{"store.example.org", "loop.example.org"} {
			if res, err := get(t, rt, "http://"+h+"/"); err != nil || res.StatusCode != 200 {
				t.Errorf("%s with its range listed: %v", h, err)
			}
		}
		if _, err := get(t, rt, "http://link.example.org/"); !errors.Is(err, ErrAddress) {
			t.Errorf("a link-local address outside the listed ranges: %v", err)
		}
		if _, err := get(t, rt, "http://127.0.0.1:9/"); !errors.Is(err, ErrHost) {
			t.Errorf("an address literal off the host list: %v", err)
		}
	})
	t.Run("metadata", func(t *testing.T) {
		f := newFake(t, http.HandlerFunc(ok200))
		f.names["meta.example.org"] = []netip.Addr{netip.MustParseAddr("169.254.169.254")}
		p := Policy{Hosts: []string{"meta.example.org"}, Allow: []netip.Prefix{mustPrefix("169.254.0.0/16")}}
		if _, err := get(t, newTransport(p, f.lookup, f.dial, ownAddrs), "http://meta.example.org/"); !errors.Is(err, ErrAddress) {
			t.Errorf("the metadata address with its range listed: %v, want ErrAddress", err)
		}
		p.MetadataCredentials = true
		if res, err := get(t, newTransport(p, f.lookup, f.dial, ownAddrs), "http://meta.example.org/"); err != nil || res.StatusCode != 200 {
			t.Errorf("the metadata address with metadata credentials on: %v", err)
		}
	})
	t.Run("resolve_once", func(t *testing.T) {
		f := newFake(t, http.HandlerFunc(ok200))
		f.names["store.example.org"] = []netip.Addr{public}
		// A second lookup would answer a loopback address: a rebinding.
		f.rebind = []netip.Addr{netip.MustParseAddr("127.0.0.1")}
		rt := newTransport(Policy{Hosts: []string{"store.example.org"}}, f.lookup, f.dial, func() []netip.Addr { return nil })
		if _, err := get(t, rt, "http://store.example.org/"); err != nil {
			t.Fatal(err)
		}
		if f.lookups != 1 || len(f.dialled) != 1 || f.dialled[0] != public.String() {
			t.Errorf("%d lookups; dialled %v; want one lookup and %s dialled", f.lookups, f.dialled, public)
		}
	})
	t.Run("no_redirect", func(t *testing.T) {
		f := newFake(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/same" {
				http.Redirect(w, r, "/other-path", http.StatusFound)
				return
			}
			http.Redirect(w, r, "http://elsewhere.example.org/", http.StatusFound)
		}))
		f.names["store.example.org"] = []netip.Addr{public}
		rt := newTransport(Policy{Hosts: []string{"store.example.org", "elsewhere.example.org"}}, f.lookup, f.dial, func() []netip.Addr { return nil })
		if _, err := get(t, rt, "http://store.example.org/"); !errors.Is(err, ErrRedirect) {
			t.Errorf("a redirect to another host: %v, want ErrRedirect", err)
		}
		if res, err := get(t, rt, "http://store.example.org/same"); err != nil || res.StatusCode != http.StatusFound {
			t.Errorf("a redirect on the same host is passed on as it is: %v", err)
		}
	})
}

// TestOutboundChecksTheConnection: a connection whose far end is not the
// address checked, as a dialler that resolved the name again would make,
// is closed and refused.
func TestOutboundChecksTheConnection(t *testing.T) {
	f := newFake(t, http.HandlerFunc(ok200))
	f.names["store.example.org"] = []netip.Addr{netip.MustParseAddr("203.0.113.7")}
	elsewhere := func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, network, f.server)
		if err != nil {
			return nil, err
		}
		return remoteConn{Conn: c, remote: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 80}}, nil
	}
	rt := newTransport(Policy{Hosts: []string{"store.example.org"}}, f.lookup, elsewhere, func() []netip.Addr { return nil })
	if _, err := get(t, rt, "http://store.example.org/"); !errors.Is(err, ErrAddress) {
		t.Errorf("a connection to another address: %v, want ErrAddress", err)
	}
}

func TestParseRanges(t *testing.T) {
	got, err := ParseRanges([]string{"127.0.0.0/8", " 10.1.2.3 ", "fd00::/8", ""})
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, p := range got {
		s = append(s, p.String())
	}
	if strings.Join(s, ",") != "127.0.0.0/8,10.1.2.3/32,fd00::/8" {
		t.Errorf("ParseRanges = %v", s)
	}
	if _, err := ParseRanges([]string{"example.org"}); err == nil {
		t.Error("a name parsed as a range")
	}
}
