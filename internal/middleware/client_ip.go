package middleware

import (
	"bytes"
	"net/netip"
	"slices"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v3"
	"github.com/rs/zerolog"
)

// clientIP makes c.IP() the address of the client: the nearest sender that is not a trusted proxy.
// Every proxy adds its sender at the end of X-Forwarded-For, so what stands before the client is
// written by the client. Fiber alone reads the first line of the header and skips what it cannot
// parse, and both let a client choose its address. So a trusted header is replaced with the result.
func clientIP(log *zerolog.Logger, trusted []netip.Prefix) fiber.Handler {
	isTrusted := func(addr netip.Addr) bool {
		return slices.ContainsFunc(trusted, func(proxy netip.Prefix) bool { return proxy.Contains(addr) })
	}
	// Apart: anybody can cause the first warning, only a trusted address the second.
	var warnNotTrusted, warnNotAddress sync.Once

	return func(c fiber.Ctx) error {
		header := &c.Request().Header
		lines := header.PeekAll(fiber.HeaderXForwardedFor)
		if len(lines) == 0 {
			return c.Next()
		}

		peer, _ := netip.AddrFromSlice(c.RequestCtx().RemoteIP())
		client := peer.Unmap()
		senders := strings.Split(string(bytes.Join(lines, []byte(","))), ",")
		for len(senders) > 0 && isTrusted(client) {
			last := len(senders) - 1
			addr, err := netip.ParseAddr(strings.TrimSpace(senders[last]))
			if err != nil {
				warnNotAddress.Do(func() {
					log.Warn().Str("sender", client.String()).Msg("This trusted proxy put something into X-Forwarded-For that is not an IP address, a port after the address is enough. Until the proxy sends plain addresses, such clients have its address in the signing history and share one rate limit")
				})
				break
			}
			client = addr.Unmap().WithZone("") // PostgreSQL knows no zones
			senders = senders[:last]
		}
		header.Set(fiber.HeaderXForwardedFor, client.String()) // Fiber ignores it if the peer is not trusted

		if len(senders) > 0 && !isTrusted(client) {
			warnNotTrusted.Do(func() {
				log.Warn().Str("sender", client.String()).Msg("X-Forwarded-For came from an address that is not in FIRMISTO_TRUSTED_PROXIES and was ignored. If this is your proxy, add it there: until then all its clients have its address in the signing history and share one rate limit")
			})
		}
		return c.Next()
	}
}
