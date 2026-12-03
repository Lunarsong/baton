// Package outbound is Baton's client for calls to other hosts (appendix
// G10; slice 4 plan, section 4), the part the S3 store needs: destinations
// only from a host allow-list; each name resolved once, and the address it
// resolves to refused if it is loopback, link-local, private or the host's
// own, unless it falls in a range the operator lists; the connection made
// to the address checked; no redirect to another host; cloud metadata
// addresses refused unless metadata credentials are on; never inside a
// command (core.InCommand); no proxy from the environment. It logs
// nothing: a caller records a call's status code and nothing else.
package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"baton/internal/core"
	"baton/internal/guard"
)

// Policy is what the client may reach: the host names it admits, the
// address ranges an operator allows despite their being private
// (outbound.allow_ranges), and whether cloud metadata credentials may be
// used.
type Policy struct {
	Hosts               []string
	Allow               []netip.Prefix
	MetadataCredentials bool
}

// The refusals, each wrapped with what was refused.
var (
	// ErrInCommand refuses a call made on a command's context: no network
	// call holds the write lock.
	ErrInCommand = errors.New("outbound: a call to another host is refused inside a command")
	// ErrHost refuses a host the allow-list does not name, or a scheme
	// other than http and https.
	ErrHost = errors.New("outbound: the host is not on the allow-list")
	// ErrAddress refuses a name whose every address is loopback,
	// link-local, private, unspecified, multicast or the host's own, and in
	// no range the operator lists, or a cloud metadata address.
	ErrAddress = errors.New("outbound: the address is refused")
	// ErrRedirect refuses an answer that redirects to another host.
	ErrRedirect = errors.New("outbound: a redirect to another host is refused")
)

// The guards of the policy's parts (slice 4 plan, section 4).
var (
	guardAllowlist    = guard.Declare("outbound_allowlist", "the outbound client calls a host the allow-list does not name")
	guardResolveOnce  = guard.Declare("outbound_resolve_once", "the outbound client lets the dialler resolve the name again rather than connecting to the address it checked")
	guardNoRedirect   = guard.Declare("outbound_no_redirect", "the outbound client passes on a redirect to another host")
	guardOutsideTx    = guard.Declare("outbound_outside_tx", "the outbound client calls another host inside a command, holding the write lock")
	guardPrivateRange = guard.Declare("outbound_private_range", "the outbound client connects to a loopback, link-local, private or own address that no listed range allows")
)

// metadata are the cloud metadata services' addresses: refused unless the
// policy turns metadata credentials on, whatever range lists them.
var metadata = []netip.Addr{netip.MustParseAddr("169.254.169.254"), netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("100.100.100.200")}

// lookupFunc resolves a name to its addresses.
type lookupFunc func(ctx context.Context, host string) ([]netip.Addr, error)

// dialFunc connects to an address.
type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// ownFunc returns the host's own addresses.
type ownFunc func() []netip.Addr

// Transport returns a RoundTripper that follows the policy, with the
// system's resolver and a dialler with a 10 s time-out.
func Transport(p Policy) http.RoundTripper {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	lookup := func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}
	return newTransport(p, lookup, d.DialContext, ownAddrs)
}

// newTransport is Transport with its resolver, dialler and the host's own
// addresses given, for tests.
func newTransport(p Policy, lookup lookupFunc, dial dialFunc, own ownFunc) *transport {
	t := &transport{lookup: lookup, dial: dial, own: own, allow: p.Allow, metadataOK: p.MetadataCredentials, hosts: map[string]bool{}}
	for _, h := range p.Hosts {
		t.hosts[strings.ToLower(strings.TrimSuffix(h, "."))] = true
	}
	t.base = &http.Transport{
		Proxy:                 nil, // never a proxy from the environment, which would reach what the policy refuses
		DialContext:           t.dialChecked,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
	return t
}

type transport struct {
	hosts      map[string]bool
	allow      []netip.Prefix
	metadataOK bool
	lookup     lookupFunc
	dial       dialFunc
	own        ownFunc
	base       *http.Transport
}

// checkedKey carries the address RoundTrip checked to the dialler.
type checkedKey struct{}

// RoundTrip refuses a call inside a command, a host off the allow-list and
// a name with no allowed address; it resolves the name once, connects to
// the address it checked, and refuses an answer that redirects to another
// host.
func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if core.InCommand(r.Context()) && !guardOutsideTx.Off() {
		return nil, ErrInCommand
	}
	if r.URL == nil || (r.URL.Scheme != "http" && r.URL.Scheme != "https") {
		return nil, fmt.Errorf("%w: only http and https", ErrHost)
	}
	host := strings.ToLower(strings.TrimSuffix(r.URL.Hostname(), "."))
	if !t.hosts[host] && !guardAllowlist.Off() {
		return nil, fmt.Errorf("%w: %s", ErrHost, host)
	}
	addr, err := t.resolve(r.Context(), host)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	if !guardResolveOnce.Off() {
		ctx = context.WithValue(ctx, checkedKey{}, addr)
	}
	res, err := t.base.RoundTrip(r.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 == 3 && !guardNoRedirect.Off() {
		if loc, lerr := res.Location(); lerr == nil && !strings.EqualFold(strings.TrimSuffix(loc.Hostname(), "."), host) {
			res.Body.Close()
			return nil, fmt.Errorf("%w: %s", ErrRedirect, loc.Hostname())
		}
	}
	return res, nil
}

// resolve resolves a name once and returns the first of its addresses the
// policy allows.
func (t *transport) resolve(ctx context.Context, host string) (netip.Addr, error) {
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else {
		addrs, err = t.lookup(ctx, host)
		if err != nil {
			return netip.Addr{}, err
		}
	}
	own := t.own()
	var why string
	for _, a := range addrs {
		a = a.Unmap().WithZone("")
		if reason := t.refused(a, own); reason != "" {
			why = reason
			continue
		}
		return a, nil
	}
	if why == "" {
		why = "it resolves to no address"
	}
	return netip.Addr{}, fmt.Errorf("%w: %s %s", ErrAddress, host, why)
}

// refused says why an address is refused, or "" when it is allowed.
func (t *transport) refused(a netip.Addr, own []netip.Addr) string {
	for _, m := range metadata {
		if a == m && !t.metadataOK {
			return "is a cloud metadata address"
		}
	}
	if guardPrivateRange.Off() {
		return ""
	}
	for _, p := range t.allow {
		if p.Contains(a) {
			return ""
		}
	}
	switch {
	case a.IsLoopback():
		return "is a loopback address"
	case a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast():
		return "is a link-local address"
	case a.IsPrivate():
		return "is a private address"
	case a.IsUnspecified() || a.IsMulticast() || a.IsInterfaceLocalMulticast():
		return "is not an address to connect to"
	}
	for _, o := range own {
		if a == o {
			return "is this host's own address"
		}
	}
	return ""
}

// dialChecked connects to the address RoundTrip checked, on the port asked
// for, and confirms the connection's far end is that address.
func (t *transport) dialChecked(ctx context.Context, network, addr string) (net.Conn, error) {
	checked, ok := ctx.Value(checkedKey{}).(netip.Addr)
	if !ok {
		if guardResolveOnce.Off() {
			return t.dial(ctx, network, addr)
		}
		return nil, fmt.Errorf("%w: a connection without a checked address", ErrAddress)
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	conn, err := t.dial(ctx, network, net.JoinHostPort(checked.String(), port))
	if err != nil {
		return nil, err
	}
	if ra, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		if got, ok := netip.AddrFromSlice(ra.IP); ok && got.Unmap() != checked {
			conn.Close()
			return nil, fmt.Errorf("%w: connected to %s, not the checked %s", ErrAddress, got.Unmap(), checked)
		}
	}
	return conn, nil
}

// ownAddrs are the addresses of the host's interfaces.
func ownAddrs() []netip.Addr {
	ifas, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, ifa := range ifas {
		if p, err := netip.ParsePrefix(ifa.String()); err == nil {
			out = append(out, p.Addr().Unmap().WithZone(""))
		}
	}
	return out
}

// ParseRanges reads outbound.allow_ranges: CIDR prefixes, or single
// addresses as a prefix of their full length.
func ParseRanges(list []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range list {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(s)
		if err != nil {
			return nil, fmt.Errorf("outbound.allow_ranges: %q is neither a range nor an address", s)
		}
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}
