package config

import (
	"fmt"
	"strings"
)

// SegmentKind is a route-template segment type.
type SegmentKind int

const (
	SegLiteral  SegmentKind = iota // exact text
	SegParam                       // {name}: exactly one non-empty segment
	SegCatchAll                    // {*} or {*name}: the rest of the path (zero or more segments); last only
)

// Segment is one parsed template segment.
type Segment struct {
	Kind  SegmentKind
	Value string // literal text, or the parameter name
}

// ParseRouteTemplate parses a normalized route template such as
// "/api/events/{id}/seats" or "/files/{*path}". Templates are matched against
// cleaned request paths, segment by segment; they are also the bounded label
// used for the route in logs and status (never the raw request path).
func ParseRouteTemplate(t string) ([]Segment, error) {
	if !strings.HasPrefix(t, "/") {
		return nil, fmt.Errorf("template %q must start with /", t)
	}
	if len(t) > 1024 {
		return nil, fmt.Errorf("template is longer than 1024 bytes")
	}
	if t == "/" {
		return nil, nil
	}
	parts := strings.Split(strings.TrimSuffix(t[1:], "/"), "/")
	out := make([]Segment, 0, len(parts))
	for i, p := range parts {
		switch {
		case p == "":
			return nil, fmt.Errorf("template %q has an empty segment", t)
		case p == "." || p == "..":
			return nil, fmt.Errorf("template %q has a dot segment", t)
		case strings.HasPrefix(p, "{*") && strings.HasSuffix(p, "}"):
			if i != len(parts)-1 {
				return nil, fmt.Errorf("template %q: catch-all must be the last segment", t)
			}
			name := p[2 : len(p)-1]
			if name != "" && !validParam(name) {
				return nil, fmt.Errorf("template %q: invalid parameter name %q", t, name)
			}
			out = append(out, Segment{Kind: SegCatchAll, Value: name})
		case strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}"):
			name := p[1 : len(p)-1]
			if !validParam(name) {
				return nil, fmt.Errorf("template %q: invalid parameter name %q", t, name)
			}
			out = append(out, Segment{Kind: SegParam, Value: name})
		case strings.ContainsAny(p, "{}"):
			return nil, fmt.Errorf("template %q: braces are only allowed around a whole segment", t)
		default:
			out = append(out, Segment{Kind: SegLiteral, Value: p})
		}
	}
	return out, nil
}

func validParam(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}
