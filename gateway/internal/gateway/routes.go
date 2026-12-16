package gateway

import (
	"net/http"
	"path"
	"slices"
	"sort"
	"strings"

	"flowshield/gateway/internal/admission"
)

// Route is an endpoint class: requests matched by path prefix (and optionally
// method) share an upstream, an optional concurrency limit, an optional rate
// limit and a body-size limit.
type Route struct {
	Name     string
	Prefix   string
	Methods  []string
	Upstream *Upstream
	Limiter  *admission.Limiter // nil: only the upstream limit applies
	Bucket   *admission.TokenBucket
	MaxBody  int64
}

type classifier struct {
	routes []*Route // sorted by prefix length, longest first
	def    *Route
}

func newClassifier(routes []*Route, def *Route) *classifier {
	sorted := slices.Clone(routes)
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i].Prefix) > len(sorted[j].Prefix) })
	return &classifier{routes: sorted, def: def}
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
	for _, rt := range c.routes {
		if !strings.HasPrefix(clean, rt.Prefix) {
			continue
		}
		if len(rt.Methods) > 0 && !slices.Contains(rt.Methods, r.Method) {
			continue
		}
		return rt
	}
	return c.def
}
