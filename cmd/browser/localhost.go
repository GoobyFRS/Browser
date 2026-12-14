package main

import (
	"net/netip"
	"net/url"
	"strings"
)

// tailscaleCGNAT is the carrier-grade NAT range Tailscale assigns IPv4
// addresses from, and tailscaleULA is its IPv6 range.
var (
	tailscaleCGNAT = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleULA   = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

// defaultScheme picks the scheme for input typed without one. Hosts on the
// local machine or private network commonly serve plain http, so they default
// to http. Everything else defaults to https.
func defaultScheme(input string) string {
	parsedURL, err := url.Parse("http://" + input)
	if err != nil {
		return "https"
	}
	if isLocalHost(parsedURL.Hostname()) {
		return "http"
	}

	return "https"
}

// isLocalHost reports whether hostname is the local machine, a private or
// Tailscale address, or a single-label or .local name on the local network.
func isLocalHost(hostname string) bool {
	lowerHost := strings.ToLower(strings.TrimSuffix(hostname, "."))
	if lowerHost == "" {
		return false
	}
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") {
		return true
	}

	address, err := netip.ParseAddr(lowerHost)
	if err != nil {
		return !strings.Contains(lowerHost, ".")
	}

	unmapped := address.Unmap()

	return unmapped.IsLoopback() ||
		unmapped.IsPrivate() ||
		unmapped.IsLinkLocalUnicast() ||
		tailscaleCGNAT.Contains(unmapped) ||
		tailscaleULA.Contains(unmapped)
}
