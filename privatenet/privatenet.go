// Package privatenet classifies IP addresses as private, extending the stdlib
// net.IP.IsPrivate() check to also cover address ranges and embedding schemes
// it misses, for the purposes of SSRF guards.
//
// This package provides:
//   - IsPrivate: extends net.IP.IsPrivate() to include RFC 6598 CGNAT (100.64.0.0/10)
//     and other special-use ranges that are not globally reachable
//   - IsLoopback: checks if an address is loopback, unspecified, or in 0.0.0.0/8
//   - IsLinkLocal: checks if an address is link-local
//   - Unwrap: decodes IPv6 addresses that carry an embedded IPv4 address
//     per RFC 4291 (IPv4-compatible), RFC 2765 (IPv4-translated), RFC 3056 (6to4),
//     RFC 6052 (NAT64 well-known), RFC 4380 (Teredo), and RFC 5214 (ISATAP).
//
// The Unwrap function is used to detect SSRF bypasses where an attacker wraps
// a disallowed IPv4 address (loopback, link-local, private, special-use) inside an
// IPv6 embedding form that, on its own, doesn't appear private.
//
// All check functions also check any IPv4 address embedded via Unwrap,
// ensuring no escapes via IPv6 embedding. The RFC 8215 NAT64 local-use prefix
// (64:ff9b:1::/48) is covered too, but because its embedding layout depends on
// the operator's prefix length, every RFC 6052 layout is checked instead of
// being unwrapped to a single address.
//
// Operator-specific translation prefixes (RFC 6052 §2.2) can't be detected.
package privatenet

import (
	"net"
	"slices"
)

var (
	// specialUsePrefixes holds ranges that are not globally reachable but are not
	// covered by net.IP.IsPrivate(). See the IANA IPv4 and IPv6 Special-Purpose
	// Address Registries.
	specialUsePrefixes = []*net.IPNet{
		mustParseCIDR("100.64.0.0/10"),   // RFC 6598 - Carrier-Grade NAT / shared address space
		mustParseCIDR("192.0.0.0/24"),    // RFC 6890 - IETF protocol assignments
		mustParseCIDR("192.0.2.0/24"),    // RFC 5737 - documentation (TEST-NET-1)
		mustParseCIDR("198.18.0.0/15"),   // RFC 2544 - benchmarking
		mustParseCIDR("198.51.100.0/24"), // RFC 5737 - documentation (TEST-NET-2)
		mustParseCIDR("203.0.113.0/24"),  // RFC 5737 - documentation (TEST-NET-3)
		mustParseCIDR("240.0.0.0/4"),     // RFC 1112 - reserved, including limited broadcast
		mustParseCIDR("100::/64"),        // RFC 6666 - discard-only
		mustParseCIDR("2001:2::/48"),     // RFC 5180 - benchmarking
		mustParseCIDR("2001:db8::/32"),   // RFC 3849 - documentation
		mustParseCIDR("3fff::/20"),       // RFC 9637 - documentation
		mustParseCIDR("5f00::/16"),       // RFC 9602 - SRv6 SIDs
		mustParseCIDR("fec0::/10"),       // RFC 3879 - deprecated site-local
	}
	// RFC 791 - "this network"
	thisNetwork = mustParseCIDR("0.0.0.0/8")
	// RFC 2765 - IPv4-translated prefix used by stateless IP/ICMP translation (SIIT)
	ipv4Translated = mustParseCIDR("::ffff:0:0:0/96")
	// RFC 6052 - NAT64 well-known prefix
	nat64WellKnown = mustParseCIDR("64:ff9b::/96")
	// RFC 8215 - NAT64 local-use prefix
	nat64LocalUse = mustParseCIDR("64:ff9b:1::/48")
	// unwrappers holds all IPv6-embedding unwrapping functions
	unwrappers = []func(net.IP) (net.IP, bool){
		unwrapIPv4Compatible,
		unwrapIPv4Translated,
		unwrap6to4,
		unwrapNAT64WellKnown,
		unwrapTeredo,
		unwrapISATAP,
	}
)

func mustParseCIDR(s string) *net.IPNet {
	_, ipnet, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return ipnet
}

// IsPrivate reports whether ip is a private address per net.IP.IsPrivate(),
// or falls within a special-use range that is not globally reachable, such as
// RFC 6598 CGNAT (100.64.0.0/10) or RFC 2544 benchmarking (198.18.0.0/15),
// including via an embedded IPv4 address.
func IsPrivate(ip net.IP) bool {
	return checkAddr(ip, isPrivateAddr)
}

// IsLoopback reports whether ip is a loopback or unspecified address, or falls
// within 0.0.0.0/8, including via an embedded IPv4 address.
func IsLoopback(ip net.IP) bool {
	return checkAddr(ip, isLoopbackAddr)
}

// IsLinkLocal reports whether ip is a link-local address (unicast or multicast),
// including via an embedded IPv4 address.
func IsLinkLocal(ip net.IP) bool {
	return checkAddr(ip, isLinkLocalAddr)
}

// Unwrap detects if ip is an IPv6 address carrying an embedded IPv4 address
// and returns the decoded IPv4 address. Returns nil if ip is not an IPv6-embeds-IPv4
// form, or if ip is already an IPv4 address. Follows the errors.Unwrap convention.
//
// RFC 8215 NAT64 local-use addresses are not unwrapped here: their layout is
// ambiguous, so the check functions handle them via nat64LocalUseCandidates.
//
// Recognizes:
//   - RFC 4291 §2.5.5 IPv4-compatible (::a.b.c.d)
//   - RFC 2765 §2.1 IPv4-translated (::ffff:0:a.b.c.d) — last 32 bits
//   - RFC 3056 6to4 (2002:a.b.c.d::/16) — bits 16–47 encode the IPv4 address
//   - RFC 6052 NAT64 well-known (64:ff9b::a.b.c.d/96) — last 32 bits
//   - RFC 4380 Teredo (2001::/32) — last 32 bits XORed with 0xFFFFFFFF
//   - RFC 5214 ISATAP (interface ID 0000:5EFE:a.b.c.d or 0200:5EFE:a.b.c.d)
func Unwrap(ip net.IP) net.IP {
	// IPv4 is not an embedding scheme.
	if ip.To4() != nil {
		return nil
	}

	// Ensure we're working with a 16-byte form (IPv6).
	if len(ip) != net.IPv6len {
		return nil
	}

	for _, fn := range unwrappers {
		if result, ok := fn(ip); ok {
			return result
		}
	}

	return nil
}

// checkAddr reports whether check matches ip, or any IPv4 address embedded in
// ip. Unwrap yields at most one embedding layer — its result, when non-nil,
// always resolves as bare IPv4 and Unwrap on it returns nil — so a single
// extra check is sufficient. NAT64 local-use addresses may carry several
// candidate IPv4 addresses (one per RFC 6052 layout); a match on any of them
// is a match.
func checkAddr(ip net.IP, check func(net.IP) bool) bool {
	if ip == nil {
		return false
	}
	if check(ip) {
		return true
	}
	if unwrapped := Unwrap(ip); unwrapped != nil && check(unwrapped) {
		return true
	}

	return slices.ContainsFunc(nat64LocalUseCandidates(ip), check)
}

// nat64LocalUseCandidates returns the IPv4 addresses embedded in an address
// from the RFC 8215 local-use prefix 64:ff9b:1::/48, read under every RFC 6052
// §2.2 layout that fits inside that /48 (/48, /56, /64 and /96). The operator
// picks the NAT64 prefix length and the address alone does not say which one
// is in use, so the caller must check every reading. Readings in 0.0.0.0/8 are
// skipped: they are what the zero padding of a different layout produces, and
// no translator forwards to that block.
func nat64LocalUseCandidates(ip net.IP) []net.IP {
	ip = ip.To16()
	if ip == nil || ip.To4() != nil || !nat64LocalUse.Contains(ip) {
		return nil
	}

	readings := [][4]byte{
		{ip[6], ip[7], ip[9], ip[10]},    // /48: bits 48-63, u octet, bits 72-87
		{ip[7], ip[9], ip[10], ip[11]},   // /56: bits 56-63, u octet, bits 72-95
		{ip[9], ip[10], ip[11], ip[12]},  // /64: bits 72-103
		{ip[12], ip[13], ip[14], ip[15]}, // /96: bits 96-127
	}

	candidates := make([]net.IP, 0, len(readings))
	for _, r := range readings {
		if r[0] == 0 {
			continue
		}
		candidates = append(candidates, net.IPv4(r[0], r[1], r[2], r[3]))
	}

	return candidates
}

func isPrivateAddr(ip net.IP) bool {
	return ip.IsPrivate() || slices.ContainsFunc(specialUsePrefixes, func(n *net.IPNet) bool {
		return n.Contains(ip)
	})
}

func isLoopbackAddr(ip net.IP) bool {
	// 0.0.0.0/8 belongs here rather than in specialUsePrefixes: ::1 unwraps to
	// 0.0.0.1, so it would otherwise be reported as private too.
	return ip.IsLoopback() || ip.IsUnspecified() || thisNetwork.Contains(ip)
}

func isLinkLocalAddr(ip net.IP) bool {
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

func unwrapIPv4Compatible(ip net.IP) (net.IP, bool) {
	// RFC 4291 §2.5.5 IPv4-compatible (::a.b.c.d / ::/96).
	// Exclude IPv4-mapped (::ffff:a.b.c.d / ::ffff:0:0/96) which stdlib already unwraps.
	// Check first 12 bytes are all zero.
	for i := range 12 {
		if ip[i] != 0 {
			return nil, false
		}
	}
	return net.IPv4(ip[12], ip[13], ip[14], ip[15]), true
}

func unwrapIPv4Translated(ip net.IP) (net.IP, bool) {
	// RFC 2765 §2.1 IPv4-translated (::ffff:0:a.b.c.d / ::ffff:0:0:0/96).
	// IPv4 is in the last 32 bits. Not to be confused with IPv4-mapped
	// (::ffff:a.b.c.d), which stdlib already unwraps.
	if ipv4Translated.Contains(ip) {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15]), true
	}
	return nil, false
}

func unwrap6to4(ip net.IP) (net.IP, bool) {
	// RFC 3056 6to4 (2002::/16). IPv4 is in bits 16–47 (bytes 2–5).
	if ip[0] == 0x20 && ip[1] == 0x02 {
		return net.IPv4(ip[2], ip[3], ip[4], ip[5]), true
	}
	return nil, false
}

func unwrapNAT64WellKnown(ip net.IP) (net.IP, bool) {
	// RFC 6052 NAT64 well-known (64:ff9b::/96). IPv4 is in the last 32 bits.
	if nat64WellKnown.Contains(ip) {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15]), true
	}
	return nil, false
}

func unwrapTeredo(ip net.IP) (net.IP, bool) {
	// RFC 4380 Teredo (2001::/32).
	// IPv4 is in the last 32 bits, XORed with 0xFFFFFFFF.
	if ip[0] == 0x20 && ip[1] == 0x01 && ip[2] == 0 && ip[3] == 0 {
		return net.IPv4(ip[12]^0xFF, ip[13]^0xFF, ip[14]^0xFF, ip[15]^0xFF), true
	}
	return nil, false
}

func unwrapISATAP(ip net.IP) (net.IP, bool) {
	// RFC 5214 ISATAP (any prefix:0000:5EFE:a.b.c.d or any prefix:0200:5EFE:a.b.c.d).
	// Check bytes 8–11 for the 0000:5EFE or 0200:5EFE pattern.
	if (ip[8] == 0 || ip[8] == 0x02) && ip[9] == 0 &&
		ip[10] == 0x5e && ip[11] == 0xfe {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15]), true
	}
	return nil, false
}
