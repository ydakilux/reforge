package webui

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Addresses that Tailscale gives to devices.
var tailscaleNetworks = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("fd7a:115c:a1e0::/48"),
}

// proxyHeaders are set by reverse proxies. The sender's address is then the one
// of the proxy and says nothing about the visitor, who may be on the internet.
var proxyHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-IP", "Via"}

// isTrustedNetwork reports whether r comes from a network that the user excused
// from the PIN. The settings are read each time, so a change applies at once.
func (s *Server) isTrustedNetwork(r *http.Request) bool {
	if s.cfg.OnGetConfig == nil {
		return false
	}
	cfg, err := s.cfg.OnGetConfig()
	if err != nil || (!cfg.Web.NoPINLocal && !cfg.Web.NoPINTailscale) {
		return false
	}
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	if !isPrivateHostName(r.Host) {
		return false
	}
	local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	from, to := addrOf(r.RemoteAddr), addrOf(local.String())
	if !from.IsValid() || !to.IsValid() {
		return false
	}
	if isTailscale(from) {
		// Both ends must match: the request then came in through Tailscale.
		return cfg.Web.NoPINTailscale && isTailscale(to)
	}
	return cfg.Web.NoPINLocal && s.isLocalNetwork(from, to)
}

// isLocalNetwork reports whether from is this machine or a private address in
// the network of the interface that has the address to.
func (s *Server) isLocalNetwork(from, to netip.Addr) bool {
	if from.IsLoopback() {
		return true
	}
	if !from.IsPrivate() && !from.IsLinkLocalUnicast() {
		return false
	}
	addrs, err := s.interfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err == nil && p.Addr().Unmap() == to && p.Contains(from) {
			return true
		}
	}
	return false
}

func isTailscale(ip netip.Addr) bool {
	for _, p := range tailscaleNetworks {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func addrOf(hostport string) netip.Addr {
	ap, err := netip.ParseAddrPort(hostport)
	if err != nil {
		return netip.Addr{}
	}
	return ap.Addr().Unmap().WithZone("")
}

// isPrivateHostName reports whether hostport is an address or a name that a web
// site cannot own and point at this machine (DNS rebinding).
func isPrivateHostName(hostport string) bool {
	if isLocalOrIP(hostport) {
		return true
	}
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return host != "" && (!strings.Contains(host, ".") ||
		strings.HasSuffix(host, ".ts.net") || strings.HasSuffix(host, ".local"))
}
