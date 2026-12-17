package gateway

import (
	"net"
	"net/http"
	"path"
	"slices"
	"sort"
	"strings"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
)

// Route is an endpoint class. A request matches a route when every configured
// condition holds: method, host, path (prefix or template) and header values.
// The route's name is its only label in metrics; templates normalise
// parameterised paths, so raw request paths never become label values.
type Route struct {
	Name       string
	Prefix     string           // path_prefix routes
	Template   string           // path template routes ("" for prefix routes)
	segs       []config.Segment // parsed template
	Methods    []string
	Hosts      []string // lowercase; "*.example.com" matches subdomains
	Headers    [][2]string
	headerAny  bool // header conditions match requests from any peer
	Workload   *Workload
	Upstream   *Upstream
	Limiter    *admission.Limiter  // nil: no route-level concurrency scope
	Controller *control.Controller // set together with Limiter
	Bucket     *admission.TokenBucket
	MaxBody    int64
	noRoute    bool // the default route of a gateway with unmatched_route: reject

	order int // configuration index (final tie-break)
}

// unconfiguredRoute labels requests refused before any configuration exists.
var unconfiguredRoute = &Route{Name: "unconfigured", Prefix: "/", Workload: &Workload{Name: "unconfigured"},
	Upstream: &Upstream{Name: "none"}}

// Label is the normalised route identifier for logs and status.
func (r *Route) Label() string {
	if r.Template != "" {
		return r.Template
	}
	return r.Prefix
}

// specificity orders routes: routes with host conditions first (virtual
// hosts, Phase 5); then longer literal path; an exact template before a
// prefix or catch-all of the same length; then header and method
// conditions; then configuration order.
func (r *Route) specificity() (lit int, exact, hosts bool, headers int, methods bool) {
	if r.Template != "" {
		exact = true
		for _, s := range r.segs {
			switch s.Kind {
			case config.SegLiteral:
				lit += 1 + len(s.Value)
			case config.SegParam:
				lit++
			case config.SegCatchAll:
				exact = false
			}
		}
	} else {
		lit = len(r.Prefix)
	}
	return lit, exact, len(r.Hosts) > 0, len(r.Headers), len(r.Methods) > 0
}

type classifier struct {
	routes []*Route // most specific first
	def    *Route
	trust  trust
}

func newClassifier(routes []*Route, def *Route, t trust) *classifier {
	sorted := slices.Clone(routes)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		al, ae, ah, ahd, am := a.specificity()
		bl, be, bh, bhd, bm := b.specificity()
		// Virtual hosts first (ADR-0017): a route bound to the request's host
		// always beats a host-less route, whatever their paths, so one
		// application's paths can never capture another application's host.
		switch {
		case ah != bh:
			return ah
		case al != bl:
			return al > bl
		case ae != be:
			return ae
		case ahd != bhd:
			return ahd > bhd
		case am != bm:
			return am
		}
		return a.order < b.order
	})
	return &classifier{routes: sorted, def: def, trust: t}
}

// classify is pure and allocation-light. It matches on the cleaned, decoded
// path so that "/a/../api/x" or "//api/x" cannot bypass a route's limits.
func (c *classifier) classify(r *http.Request) *Route {
	p := r.URL.Path
	if p == "" {
		p = "/"
	}
	clean := path.Clean(p)
	if strings.HasSuffix(p, "/") && clean != "/" {
		clean += "/"
	}
	host := ""
	peerTrusted := false
	peerChecked := false
	for _, rt := range c.routes {
		if len(rt.Methods) > 0 && !slices.Contains(rt.Methods, r.Method) {
			continue
		}
		if rt.Template != "" {
			if !matchTemplate(rt.segs, clean) {
				continue
			}
		} else if !strings.HasPrefix(clean, rt.Prefix) {
			continue
		}
		if len(rt.Hosts) > 0 {
			if host == "" {
				host = normHost(r.Host)
			}
			if !matchHost(rt.Hosts, host) {
				continue
			}
		}
		if len(rt.Headers) > 0 {
			if !rt.headerAny {
				if !peerChecked {
					peerTrusted, peerChecked = c.trust.trusted(peerAddr(r.RemoteAddr)), true
				}
				if !peerTrusted {
					continue
				}
			}
			ok := true
			for _, h := range rt.Headers {
				if r.Header.Get(h[0]) != h[1] {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		return rt
	}
	return c.def
}

func normHost(h string) string {
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	return strings.ToLower(strings.TrimSuffix(h, "."))
}

func matchHost(hosts []string, host string) bool {
	for _, h := range hosts {
		if h == host {
			return true
		}
		if suffix, ok := strings.CutPrefix(h, "*"); ok && strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
			return true
		}
	}
	return false
}

// matchTemplate matches a cleaned path against template segments without
// allocating. A trailing slash is ignored.
func matchTemplate(segs []config.Segment, p string) bool {
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	for i, s := range segs {
		if s.Kind == config.SegCatchAll {
			return true
		}
		if p == "" {
			return false
		}
		seg := p
		rest := ""
		if j := strings.IndexByte(p, '/'); j >= 0 {
			seg, rest = p[:j], p[j+1:]
		}
		if s.Kind == config.SegLiteral && seg != s.Value {
			return false
		}
		if s.Kind == config.SegParam && seg == "" {
			return false
		}
		p = rest
		if i == len(segs)-1 {
			return p == ""
		}
	}
	return p == ""
}
