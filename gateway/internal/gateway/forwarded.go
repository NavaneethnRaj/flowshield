package gateway

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// trust decides whether forwarding headers from the immediate peer are believed.
type trust struct{ prefixes []netip.Prefix }

func (t trust) trusted(ip netip.Addr) bool {
	for _, p := range t.prefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func peerAddr(remoteAddr string) netip.Addr {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap()
}

// clientIP returns the address used for logging and (later) per-client limits:
// the peer itself, or — if the peer is a trusted proxy — the rightmost
// X-Forwarded-For entry that is not a trusted proxy.
func (t trust) clientIP(r *http.Request) netip.Addr {
	peer := peerAddr(r.RemoteAddr)
	if !peer.IsValid() || !t.trusted(peer) {
		return peer
	}
	hops := forwardedFor(r.Header)
	for i := len(hops) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(hops[i])
		if err != nil {
			return peer // malformed chain: do not believe it
		}
		ip = ip.Unmap()
		if !t.trusted(ip) {
			return ip
		}
	}
	return peer
}

func forwardedFor(h http.Header) []string {
	var hops []string
	for _, v := range h.Values("X-Forwarded-For") {
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				hops = append(hops, p)
			}
		}
	}
	return hops
}

// setForwarded rewrites forwarding headers on the outbound request. Incoming
// values are kept only when the peer is trusted; otherwise they are replaced
// with the gateway's own view of the connection.
func (t trust) setForwarded(in, out *http.Request) {
	peer := peerAddr(in.RemoteAddr)
	proto := "http"
	if in.TLS != nil {
		proto = "https"
	}
	out.Header.Del("X-Forwarded-For")
	out.Header.Del("X-Forwarded-Host")
	out.Header.Del("X-Forwarded-Proto")
	if peer.IsValid() && t.trusted(peer) {
		chain := forwardedFor(in.Header)
		chain = append(chain, peer.String())
		out.Header.Set("X-Forwarded-For", strings.Join(chain, ", "))
		if v := in.Header.Get("X-Forwarded-Proto"); v == "http" || v == "https" {
			proto = v
		}
		host := in.Header.Get("X-Forwarded-Host")
		if host == "" {
			host = in.Host
		}
		out.Header.Set("X-Forwarded-Host", host)
		out.Header.Set("X-Forwarded-Proto", proto)
		return
	}
	out.Header.Del("Forwarded")
	out.Header.Del("X-Real-Ip")
	if peer.IsValid() {
		out.Header.Set("X-Forwarded-For", peer.String())
	}
	out.Header.Set("X-Forwarded-Host", in.Host)
	out.Header.Set("X-Forwarded-Proto", proto)
}
