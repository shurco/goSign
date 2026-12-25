package netguard

import (
	"net/netip"
	"slices"
)

// special are the addresses that no server on the internet has. IPv4 follows the special-purpose
// registry of IANA. IPv6 leaves only 2000::/3, from which all public addresses are given out,
// without its special parts.
var special = prefixes(
	"0.0.0.0/8",       // this host
	"10.0.0.0/8",      // private
	"100.64.0.0/10",   // carrier-grade NAT
	"127.0.0.0/8",     // loopback
	"169.254.0.0/16",  // link-local
	"172.16.0.0/12",   // private
	"192.0.0.0/24",    // protocol assignments
	"192.0.2.0/24",    // documentation
	"192.88.99.0/24",  // 6to4 relays
	"192.168.0.0/16",  // private
	"198.18.0.0/15",   // benchmarks
	"198.51.100.0/24", // documentation
	"203.0.113.0/24",  // documentation
	"224.0.0.0/4",     // multicast
	"240.0.0.0/4",     // reserved, broadcast

	"::/3",          // loopback, IPv4-compatible, local NAT64, discard-only
	"4000::/2",      // not given out, segment routing
	"8000::/1",      // unique local, link-local, site-local, multicast
	"2001::/23",     // protocol assignments, Teredo
	"2001:db8::/32", // documentation
	"2002::/16",     // 6to4
	"3fff::/20",     // documentation
)

// metadata are the services where a cloud gives a machine its passwords and tokens.
// No policy and no setting allows them.
var metadata = prefixes(
	"169.254.169.254/32",     // AWS, Google Cloud, Azure, Oracle, DigitalOcean, Hetzner, OpenStack
	"169.254.170.2/32",       // AWS ECS
	"169.254.170.23/32",      // AWS EKS
	"169.254.42.42/32",       // Scaleway
	"169.254.0.23/32",        // Tencent Cloud
	"100.100.100.200/32",     // Alibaba Cloud
	"168.63.129.16/32",       // Azure, a public address
	"192.0.0.192/32",         // Oracle Cloud Classic
	"fd00:ec2::254/128",      // AWS
	"fd00:ec2::23/128",       // AWS EKS
	"fd20:ce::254/128",       // Google Cloud
	"fd00:42::42/128",        // Scaleway
	"fe80::a9fe:a9fe/128",    // OpenStack
	"169.254.169.252/32",     // Google Kubernetes Engine
	"169.254.10.10/32",       // Tencent Cloud
	"100.96.0.96/32",         // Volcengine, BytePlus
	"fd00:c1::a9fe:a9fe/128", // Oracle Cloud
	"fd00:a9fe:a9fe::1/128",  // Akamai (Linode)
	"fd00:100::100:200/128",  // Alibaba Cloud, unconfirmed: only an issue of cloud-init names it
)

// nat64 is how a network without IPv4 reaches the IPv4 internet: DNS there answers with
// such addresses for usual public servers.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// embeddings are the IPv6 addresses that carry an IPv4 address from the byte offset on.
var embeddings = []struct {
	prefix netip.Prefix
	offset int
}{
	{nat64, 12},
	{netip.MustParsePrefix("64:ff9b:1::/48"), 12},  // local NAT64
	{netip.MustParsePrefix("2002::/16"), 2},        // 6to4
	{netip.MustParsePrefix("::/96"), 12},           // IPv4-compatible
	{netip.MustParsePrefix("::ffff:0:0:0/96"), 12}, // IPv4-translated
}

// allows tells whether the policy lets a connection go to addr.
func (p Policy) allows(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("") // a prefix contains neither the mapped form nor zones
	carried := carriedIPv4(addr)
	if nat64.Contains(addr) {
		addr = carried
	}

	switch {
	case contains(metadata, addr) || contains(metadata, carried):
		return false
	case p.internal || contains(p.allowed, addr):
		return true
	default:
		return !contains(special, addr)
	}
}

// carriedIPv4 returns the IPv4 address inside an IPv6 one, or addr itself if there is none.
func carriedIPv4(addr netip.Addr) netip.Addr {
	for _, e := range embeddings {
		if e.prefix.Contains(addr) {
			bytes := addr.As16()
			return netip.AddrFrom4([4]byte(bytes[e.offset:]))
		}
	}
	return addr
}

func contains(nets []netip.Prefix, addr netip.Addr) bool {
	return slices.ContainsFunc(nets, func(net netip.Prefix) bool { return net.Contains(addr) })
}

func prefixes(values ...string) []netip.Prefix {
	nets := make([]netip.Prefix, len(values))
	for i, value := range values {
		nets[i] = netip.MustParsePrefix(value)
	}
	return nets
}
