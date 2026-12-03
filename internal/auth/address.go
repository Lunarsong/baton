package auth

import (
	"net/netip"

	"baton/internal/guard"
)

var guardThrottleV6 = guard.Declare("throttle_v6_prefix", "the address throttles count each IPv6 address apart instead of by its /64")

// The address bindings a connection may have (appendix A3). They govern both
// the session token's address and the connection token's two-address rule.
const (
	BindSubnet = "subnet" // the same /24 for IPv4 or /64 for IPv6 (the default)
	BindExact  = "exact"
	BindOff    = "off"
)

// SameAddress reports whether two client addresses match under a binding:
// subnet compares the /24 of IPv4 or the /64 of IPv6, exact the whole
// address, and off matches anything. An IPv4-mapped IPv6 address compares as
// IPv4. A bound address that cannot be parsed matches only under off.
func SameAddress(binding, bound string, addr netip.Addr) bool {
	if binding == BindOff {
		return true
	}
	b, err := netip.ParseAddr(bound)
	if err != nil || !addr.IsValid() {
		return false
	}
	b, addr = b.Unmap(), addr.Unmap()
	if b.Is4() != addr.Is4() {
		return false
	}
	if binding == BindExact {
		return b == addr
	}
	bits := 64
	if b.Is4() {
		bits = 24
	}
	pb, err1 := b.Prefix(bits)
	pa, err2 := addr.Prefix(bits)
	return err1 == nil && err2 == nil && pb == pa
}

// AddrString is how an address is stored: unmapped, or "" when unknown.
func AddrString(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	return a.Unmap().String()
}

// ThrottleKey is how a client address counts against a per-address
// throttle: an IPv4 address whole, an IPv6 address by its /64, since one
// client commonly holds a whole /64 and could otherwise rotate through it.
func ThrottleKey(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	a = a.Unmap()
	if a.Is4() || guardThrottleV6.Off() {
		return a.String()
	}
	p, err := a.Prefix(64)
	if err != nil {
		return a.String()
	}
	return p.String()
}
