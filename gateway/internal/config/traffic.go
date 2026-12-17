package config

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Phase 4: workloads, shared budgets, policies, queues, client rate limits,
// circuit breakers and long-lived connections. See
// docs/architecture/12-traffic-management.md.

// Bounds on configuration objects (every structure derived from them is bounded too).
const (
	MaxWorkloads        = 256
	MaxBudgets          = 128
	MaxPolicies         = 64
	MaxQueueLength      = 100_000
	MaxQueueTotal       = 1_000_000
	MaxClientsCeiling   = 10_000_000
	MaxRouteHeaders     = 8
	MaxRouteHosts       = 64
	MaxBudgetsPerWL     = 8
	MaxBudgetCost       = 1_000
	MaxWorkloadWeight   = 1_000
	DefaultWorkloadName = "default"
)

// Priorities, highest first. Business importance is never inferred: the
// default for every workload is "normal".
const (
	PriorityCritical = "critical"
	PriorityHigh     = "high"
	PriorityNormal   = "normal"
	PriorityLow      = "low"
)

var priorityLevels = map[string]int{PriorityCritical: 0, PriorityHigh: 1, PriorityNormal: 2, PriorityLow: 3}

// PriorityLevel maps a priority name to its level (0 = highest).
func PriorityLevel(p string) int { return priorityLevels[p] }

// NumPriorityLevels is the number of priority levels.
const NumPriorityLevels = 4

// Admission strategies.
const (
	AdmissionReject = "reject" // no waiting: reject when a scope is full
	AdmissionQueue  = "queue"  // wait in a bounded queue up to max_wait
)

// Queue strategies.
const (
	QueueFIFO = "fifo"
	QueueLIFO = "lifo" // newest first; opt-in only (ADR-0015)
)

// QueueConfig bounds a workload's waiter queue.
type QueueConfig struct {
	Strategy  string        `yaml:"strategy" json:"strategy,omitempty"`
	MaxLength int           `yaml:"max_length" json:"max_length,omitempty"`
	MaxWait   time.Duration `yaml:"max_wait" json:"max_wait,omitempty"`
}

// LongLivedConfig: requests of the workload (and WebSocket upgrades) hold a
// stream slot instead of a concurrency permit, never queue, and end after max_duration.
type LongLivedConfig struct {
	MaxStreams  int           `yaml:"max_streams" json:"max_streams,omitempty"`
	MaxDuration time.Duration `yaml:"max_duration" json:"max_duration,omitempty"`
}

// ProtectionPolicy is the set of protection settings a policy bundles and a
// workload may override. Unset (zero/nil) fields inherit.
type ProtectionPolicy struct {
	Admission       string             `yaml:"admission" json:"admission,omitempty"`
	Queue           *QueueConfig       `yaml:"queue" json:"queue,omitempty"`
	Priority        string             `yaml:"priority" json:"priority,omitempty"`
	Weight          int                `yaml:"weight" json:"weight,omitempty"`
	Deadline        time.Duration      `yaml:"deadline" json:"deadline,omitempty"`
	RateLimit       *RateLimitConfig   `yaml:"rate_limit" json:"rate_limit,omitempty"`
	ClientRateLimit *RateLimitConfig   `yaml:"client_rate_limit" json:"client_rate_limit,omitempty"`
	Concurrency     *ConcurrencyConfig `yaml:"concurrency" json:"concurrency,omitempty"`
	LongLived       *LongLivedConfig   `yaml:"long_lived" json:"long_lived,omitempty"`
}

// PolicyConfig is a named, reusable protection policy.
type PolicyConfig struct {
	Name             string `yaml:"name" json:"name"`
	ProtectionPolicy `yaml:",inline"`
}

// BudgetConfig is a shared-resource concurrency budget (for example, a
// database that several endpoints use). Units are "cost" units.
type BudgetConfig struct {
	Name           string             `yaml:"name" json:"name"`
	MaxConcurrency int                `yaml:"max_concurrency" json:"max_concurrency"`
	Concurrency    *ConcurrencyConfig `yaml:"concurrency" json:"concurrency,omitempty"`
}

// BudgetRef: a workload draws `cost` units of a budget per request.
type BudgetRef struct {
	Name string `yaml:"name" json:"name"`
	Cost int    `yaml:"cost" json:"cost,omitempty"`
}

// WorkloadConfig is a workload group: routes map to it, and it carries a
// protection policy, an optional concurrency scope and shared budgets.
type WorkloadConfig struct {
	Name             string      `yaml:"name" json:"name"`
	Policy           string      `yaml:"policy" json:"policy,omitempty"`
	MaxConcurrency   int         `yaml:"max_concurrency" json:"max_concurrency,omitempty"`
	Budgets          []BudgetRef `yaml:"budgets" json:"budgets,omitempty"`
	ProtectionPolicy `yaml:",inline"`
}

// QueueLimits are gateway-wide queue settings.
type QueueLimits struct {
	MaxTotal      int           `yaml:"max_total" json:"max_total"`
	AgingInterval time.Duration `yaml:"aging_interval" json:"aging_interval"`
	// StarvationGuard: every n-th grant goes to the longest-waiting request
	// regardless of priority (0 disables; default 10, i.e. ≥ ~10 % for waiting lower priorities).
	StarvationGuard int `yaml:"starvation_guard" json:"starvation_guard"`
}

// CircuitBreakerConfig: per-upstream breaker. Only upstream failures count.
type CircuitBreakerConfig struct {
	Enabled          *bool         `yaml:"enabled" json:"enabled,omitempty"`
	Window           time.Duration `yaml:"window" json:"window,omitempty"`
	MinRequests      int           `yaml:"min_requests" json:"min_requests,omitempty"`
	FailureRatio     float64       `yaml:"failure_ratio" json:"failure_ratio,omitempty"`
	OpenDuration     time.Duration `yaml:"open_duration" json:"open_duration,omitempty"`
	HalfOpenRequests int           `yaml:"half_open_requests" json:"half_open_requests,omitempty"`
	FailureStatuses  []int         `yaml:"failure_statuses" json:"failure_statuses,omitempty"`
}

// On reports whether the breaker is enabled.
func (c CircuitBreakerConfig) On() bool { return c.Enabled == nil || *c.Enabled }

// DefaultCircuitBreaker returns conservative breaker defaults.
func DefaultCircuitBreaker() CircuitBreakerConfig {
	t := true
	return CircuitBreakerConfig{Enabled: &t, Window: 10 * time.Second, MinRequests: 20, FailureRatio: 0.5,
		OpenDuration: 5 * time.Second, HalfOpenRequests: 3, FailureStatuses: []int{502, 503, 504}}
}

// Route header-condition sources.
const (
	HeaderSourceTrustedProxy = "trusted_proxy"
	HeaderSourceAny          = "any"
)

// Client identity sources.
const (
	ClientIdentityIP     = "ip"
	clientIdentityHeader = "header:"
)

// ClientIdentityHeader returns the header name when identity comes from a header.
func (l LimitsConfig) ClientIdentityHeader() string {
	h, _ := strings.CutPrefix(l.ClientIdentity, clientIdentityHeader)
	if h == l.ClientIdentity {
		return ""
	}
	return h
}

// Workload is a fully resolved workload (policy and defaults applied).
type Workload struct {
	Name            string
	Admission       string
	Queue           QueueConfig
	Priority        string
	Level           int
	Weight          int
	Deadline        time.Duration
	RateLimit       *RateLimitConfig
	ClientRateLimit *RateLimitConfig
	Concurrency     *ConcurrencyConfig // nil: no workload-level concurrency scope
	Budgets         []BudgetRef        // sorted by name, costs defaulted to 1
	LongLived       *LongLivedConfig   // nil: not long-lived
}

func defaultQueue() QueueConfig {
	return QueueConfig{Strategy: QueueFIFO, MaxLength: 128, MaxWait: 250 * time.Millisecond}
}

// overlay copies the set fields of src over dst.
func (dst *ProtectionPolicy) overlay(src ProtectionPolicy) {
	if src.Admission != "" {
		dst.Admission = src.Admission
	}
	if src.Queue != nil {
		q := QueueConfig{}
		if dst.Queue != nil {
			q = *dst.Queue
		}
		if src.Queue.Strategy != "" {
			q.Strategy = src.Queue.Strategy
		}
		if src.Queue.MaxLength != 0 {
			q.MaxLength = src.Queue.MaxLength
		}
		if src.Queue.MaxWait != 0 {
			q.MaxWait = src.Queue.MaxWait
		}
		dst.Queue = &q
	}
	if src.Priority != "" {
		dst.Priority = src.Priority
	}
	if src.Weight != 0 {
		dst.Weight = src.Weight
	}
	if src.Deadline != 0 {
		dst.Deadline = src.Deadline
	}
	if src.RateLimit != nil {
		dst.RateLimit = src.RateLimit
	}
	if src.ClientRateLimit != nil {
		dst.ClientRateLimit = src.ClientRateLimit
	}
	if src.Concurrency != nil {
		dst.Concurrency = src.Concurrency
	}
	if src.LongLived != nil {
		dst.LongLived = src.LongLived
	}
}

// workloadConfigs returns the configured workloads plus the default workload
// when it is not configured explicitly.
func (c *Config) workloadConfigs() []WorkloadConfig {
	name := c.DefaultWorkloadName()
	for _, w := range c.Workloads {
		if w.Name == name {
			return c.Workloads
		}
	}
	return append(slices.Clone(c.Workloads), WorkloadConfig{Name: name})
}

// DefaultWorkloadName is the workload of requests that match no route (and of
// routes without a workload).
func (c *Config) DefaultWorkloadName() string {
	if c.Limits.DefaultWorkload == "" {
		return DefaultWorkloadName
	}
	return c.Limits.DefaultWorkload
}

// Workloads returns every resolved workload, the default workload included.
func (c *Config) ResolvedWorkloads() []Workload {
	policies := map[string]ProtectionPolicy{}
	for _, p := range c.Policies {
		policies[p.Name] = p.ProtectionPolicy
	}
	var out []Workload
	for _, wc := range c.workloadConfigs() {
		var p ProtectionPolicy
		if wc.Policy != "" {
			p.overlay(policies[wc.Policy])
		}
		p.overlay(wc.ProtectionPolicy)
		w := Workload{Name: wc.Name, Admission: p.Admission, Priority: p.Priority, Weight: p.Weight,
			Deadline: p.Deadline, RateLimit: p.RateLimit, ClientRateLimit: p.ClientRateLimit, LongLived: p.LongLived}
		if w.Admission == "" {
			w.Admission = AdmissionReject
		}
		w.Queue = defaultQueue()
		if p.Queue != nil {
			if p.Queue.Strategy != "" {
				w.Queue.Strategy = p.Queue.Strategy
			}
			if p.Queue.MaxLength != 0 {
				w.Queue.MaxLength = p.Queue.MaxLength
			}
			if p.Queue.MaxWait != 0 {
				w.Queue.MaxWait = p.Queue.MaxWait
			}
		}
		if w.Priority == "" {
			w.Priority = PriorityNormal
		}
		w.Level = PriorityLevel(w.Priority)
		if w.Weight == 0 {
			w.Weight = 1
		}
		switch {
		case p.Concurrency != nil:
			maxLimit := wc.MaxConcurrency
			if maxLimit == 0 {
				maxLimit = c.Limits.MaxConcurrency
			}
			cc := resolve(p.Concurrency, maxLimit)
			w.Concurrency = &cc
		case wc.MaxConcurrency > 0:
			cc := resolve(&ConcurrencyConfig{Algorithm: AlgorithmFixed}, wc.MaxConcurrency)
			w.Concurrency = &cc
		}
		for _, b := range wc.Budgets {
			if b.Cost == 0 {
				b.Cost = 1
			}
			w.Budgets = append(w.Budgets, b)
		}
		sort.Slice(w.Budgets, func(i, j int) bool { return w.Budgets[i].Name < w.Budgets[j].Name })
		if w.LongLived != nil {
			ll := *w.LongLived
			if ll.MaxStreams == 0 {
				ll.MaxStreams = c.Limits.LongLived.MaxStreams
			}
			if ll.MaxDuration == 0 {
				ll.MaxDuration = c.Limits.LongLived.MaxDuration
			}
			w.LongLived = &ll
		}
		out = append(out, w)
	}
	return out
}

// BudgetConcurrency returns the effective controller configuration of budget i.
func (c *Config) BudgetConcurrency(i int) ConcurrencyConfig {
	b := c.Budgets[i]
	if b.Concurrency != nil {
		maxLimit := b.MaxConcurrency
		if maxLimit == 0 {
			maxLimit = c.Limits.MaxConcurrency
		}
		return resolve(b.Concurrency, maxLimit)
	}
	return resolve(&ConcurrencyConfig{Algorithm: AlgorithmFixed}, b.MaxConcurrency)
}

// EffectiveCircuitBreaker returns upstream i's breaker configuration with defaults.
func (c *Config) EffectiveCircuitBreaker(i int) CircuitBreakerConfig {
	d := DefaultCircuitBreaker()
	if c.Limits.CircuitBreaker != nil {
		mergeCB(&d, *c.Limits.CircuitBreaker)
	}
	if cb := c.Upstreams[i].CircuitBreaker; cb != nil {
		mergeCB(&d, *cb)
	}
	return d
}

func mergeCB(d *CircuitBreakerConfig, s CircuitBreakerConfig) {
	if s.Enabled != nil {
		d.Enabled = s.Enabled
	}
	if s.Window != 0 {
		d.Window = s.Window
	}
	if s.MinRequests != 0 {
		d.MinRequests = s.MinRequests
	}
	if s.FailureRatio != 0 {
		d.FailureRatio = s.FailureRatio
	}
	if s.OpenDuration != 0 {
		d.OpenDuration = s.OpenDuration
	}
	if s.HalfOpenRequests != 0 {
		d.HalfOpenRequests = s.HalfOpenRequests
	}
	if s.FailureStatuses != nil {
		d.FailureStatuses = s.FailureStatuses
	}
}

// ---- validation -----------------------------------------------------------------

func validName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func (c *Config) validateTraffic(add func(string, ...any)) {
	l := c.Limits
	if l.Queue.MaxTotal < 0 || l.Queue.MaxTotal > MaxQueueTotal {
		add("limits.queue.max_total must be in [0, %d]", MaxQueueTotal)
	}
	if l.Queue.AgingInterval < time.Millisecond || l.Queue.AgingInterval > time.Minute {
		add("limits.queue.aging_interval must be in [1ms, 1m]")
	}
	if g := l.Queue.StarvationGuard; g != 0 && (g < 2 || g > 1000) {
		add("limits.queue.starvation_guard must be 0 (off) or in [2, 1000]")
	}
	if l.ClientIdentity != ClientIdentityIP {
		h := l.ClientIdentityHeader()
		if h == "" || strings.ContainsAny(h, " :\t") {
			add("limits.client_identity must be %q or \"header:<Name>\"", ClientIdentityIP)
		}
	}
	if l.MaxClients < 1 || l.MaxClients > MaxClientsCeiling {
		add("limits.max_clients must be in [1, %d]", MaxClientsCeiling)
	}
	if l.ClientIdleTTL < time.Second || l.ClientIdleTTL > MaxTimeoutCeiling {
		add("limits.client_idle_ttl must be in [1s, %s]", MaxTimeoutCeiling)
	}
	validateLongLived("limits.long_lived", l.LongLived, add)
	if l.CircuitBreaker != nil {
		validateCB("limits.circuit_breaker", *l.CircuitBreaker, add)
	}

	if len(c.Policies) > MaxPolicies {
		add("at most %d policies are supported", MaxPolicies)
	}
	policies := map[string]bool{}
	for i, p := range c.Policies {
		pp := fmt.Sprintf("policies[%d] (%s)", i, p.Name)
		if !validName(p.Name) || policies[p.Name] {
			add("%s: name is required, unique, and [A-Za-z0-9._-]{1,64}", pp)
		}
		policies[p.Name] = true
		c.validatePolicy(pp, p.ProtectionPolicy, add)
	}

	if len(c.Budgets) > MaxBudgets {
		add("at most %d budgets are supported", MaxBudgets)
	}
	budgets := map[string]bool{}
	for i, b := range c.Budgets {
		pb := fmt.Sprintf("budgets[%d] (%s)", i, b.Name)
		if !validName(b.Name) || budgets[b.Name] {
			add("%s: name is required, unique, and [A-Za-z0-9._-]{1,64}", pb)
		}
		budgets[b.Name] = true
		if b.Concurrency == nil && (b.MaxConcurrency < 1 || b.MaxConcurrency > MaxConcurrencyCeiling) {
			add("%s: max_concurrency must be in [1, %d]", pb, MaxConcurrencyCeiling)
		}
		if b.MaxConcurrency < 0 || b.MaxConcurrency > MaxConcurrencyCeiling {
			add("%s: max_concurrency must be in [0, %d]", pb, MaxConcurrencyCeiling)
		}
		if b.Concurrency != nil {
			c.BudgetConcurrency(i).validate(pb+".concurrency", add)
		}
	}

	if len(c.Workloads) > MaxWorkloads {
		add("at most %d workloads are supported", MaxWorkloads)
	}
	workloads := map[string]bool{}
	for i, w := range c.Workloads {
		pw := fmt.Sprintf("workloads[%d] (%s)", i, w.Name)
		if !validName(w.Name) || workloads[w.Name] {
			add("%s: name is required, unique, and [A-Za-z0-9._-]{1,64}", pw)
		}
		workloads[w.Name] = true
		if w.Policy != "" && !policies[w.Policy] {
			add("%s: unknown policy %q", pw, w.Policy)
		}
		if w.MaxConcurrency < 0 || w.MaxConcurrency > MaxConcurrencyCeiling {
			add("%s: max_concurrency must be in [0, %d]", pw, MaxConcurrencyCeiling)
		}
		if len(w.Budgets) > MaxBudgetsPerWL {
			add("%s: at most %d budgets per workload", pw, MaxBudgetsPerWL)
		}
		seen := map[string]bool{}
		for _, b := range w.Budgets {
			if !budgets[b.Name] {
				add("%s: unknown budget %q", pw, b.Name)
			}
			if seen[b.Name] {
				add("%s: budget %q listed twice", pw, b.Name)
			}
			seen[b.Name] = true
			if b.Cost < 0 || b.Cost > MaxBudgetCost {
				add("%s: budget %q cost must be in [1, %d]", pw, b.Name, MaxBudgetCost)
			}
		}
		c.validatePolicy(pw, w.ProtectionPolicy, add)
	}
	if def := c.DefaultWorkloadName(); !validName(def) {
		add("limits.default_workload %q is not a valid name", def)
	}
	// Validate the resolved result (policy + overrides + defaults).
	for _, w := range c.ResolvedWorkloads() {
		pw := "workload " + w.Name
		if w.Concurrency != nil {
			w.Concurrency.validate(pw+".concurrency", add)
		}
		for _, b := range w.Budgets {
			for i, bc := range c.Budgets {
				if bc.Name == b.Name && b.Cost > c.BudgetConcurrency(i).MaxLimit {
					add("%s: budget %q cost %d exceeds the budget's max_limit", pw, b.Name, b.Cost)
				}
			}
		}
		if w.Admission == AdmissionQueue && l.Queue.MaxTotal == 0 {
			add("%s: admission \"queue\" requires limits.queue.max_total > 0", pw)
		}
	}
}

func (c *Config) validatePolicy(p string, pp ProtectionPolicy, add func(string, ...any)) {
	switch pp.Admission {
	case "", AdmissionQueue, AdmissionReject:
	default:
		add("%s: admission must be %q or %q", p, AdmissionQueue, AdmissionReject)
	}
	if q := pp.Queue; q != nil {
		switch q.Strategy {
		case "", QueueFIFO, QueueLIFO:
		default:
			add("%s: queue.strategy must be %q or %q", p, QueueFIFO, QueueLIFO)
		}
		if q.MaxLength < 0 || q.MaxLength > MaxQueueLength {
			add("%s: queue.max_length must be in [1, %d]", p, MaxQueueLength)
		}
		if q.MaxWait < 0 || q.MaxWait > 5*time.Minute {
			add("%s: queue.max_wait must be in (0, 5m]", p)
		}
	}
	if _, ok := priorityLevels[pp.Priority]; pp.Priority != "" && !ok {
		add("%s: priority must be critical, high, normal or low", p)
	}
	if pp.Weight < 0 || pp.Weight > MaxWorkloadWeight {
		add("%s: weight must be in [1, %d]", p, MaxWorkloadWeight)
	}
	if pp.Deadline < 0 || pp.Deadline > MaxTimeoutCeiling {
		add("%s: deadline must be in [0, %s]", p, MaxTimeoutCeiling)
	}
	if pp.RateLimit != nil {
		validateRate(p+".rate_limit", *pp.RateLimit, add)
	}
	if pp.ClientRateLimit != nil {
		validateRate(p+".client_rate_limit", *pp.ClientRateLimit, add)
	}
	if pp.LongLived != nil {
		ll := *pp.LongLived
		if ll.MaxStreams < 0 || ll.MaxStreams > MaxConnectionsCeiling {
			add("%s: long_lived.max_streams must be in [1, %d]", p, MaxConnectionsCeiling)
		}
		if ll.MaxDuration < 0 || ll.MaxDuration > MaxTimeoutCeiling {
			add("%s: long_lived.max_duration must be in (0, %s]", p, MaxTimeoutCeiling)
		}
	}
	if pp.Concurrency != nil && pp.Concurrency.Algorithm != "" {
		switch pp.Concurrency.Algorithm {
		case AlgorithmFixed, AlgorithmAIMD, AlgorithmGradient:
		default:
			add("%s: concurrency.algorithm must be fixed, aimd or gradient", p)
		}
	}
}

func validateLongLived(p string, ll LongLivedConfig, add func(string, ...any)) {
	if ll.MaxStreams < 1 || ll.MaxStreams > MaxConnectionsCeiling {
		add("%s.max_streams must be in [1, %d]", p, MaxConnectionsCeiling)
	}
	if ll.MaxDuration <= 0 || ll.MaxDuration > MaxTimeoutCeiling {
		add("%s.max_duration must be in (0, %s]", p, MaxTimeoutCeiling)
	}
}

func validateCB(p string, cb CircuitBreakerConfig, add func(string, ...any)) {
	if cb.Window < 0 || (cb.Window != 0 && (cb.Window < time.Second || cb.Window > time.Hour)) {
		add("%s.window must be in [1s, 1h]", p)
	}
	if cb.MinRequests < 0 || cb.MinRequests > 1_000_000 {
		add("%s.min_requests must be in [1, 1000000]", p)
	}
	if cb.FailureRatio < 0 || cb.FailureRatio > 1 {
		add("%s.failure_ratio must be in (0, 1]", p)
	}
	if cb.OpenDuration < 0 || cb.OpenDuration > time.Hour {
		add("%s.open_duration must be in (0, 1h]", p)
	}
	if cb.HalfOpenRequests < 0 || cb.HalfOpenRequests > 1000 {
		add("%s.half_open_requests must be in [1, 1000]", p)
	}
	for _, s := range cb.FailureStatuses {
		if s < 500 || s > 599 {
			add("%s.failure_statuses: %d is not a 5xx status", p, s)
		}
	}
}
