package config

import (
	"fmt"
	"time"
)

// Concurrency-control algorithms and operating modes (docs/architecture/11-adaptive-concurrency.md).
const (
	AlgorithmFixed    = "fixed"
	AlgorithmAIMD     = "aimd"
	AlgorithmGradient = "gradient"

	ModeProtect = "protect" // enforce the controller's limit
	ModeObserve = "observe" // advise only; enforce max_limit (operator safety limit)
)

// ConcurrencyConfig configures the concurrency controller of one scope
// (an upstream, or a route).
type ConcurrencyConfig struct {
	Algorithm string `yaml:"algorithm" json:"algorithm"`
	Mode      string `yaml:"mode" json:"mode"`

	InitialLimit int `yaml:"initial_limit" json:"initial_limit"`
	MinLimit     int `yaml:"min_limit" json:"min_limit"`
	MaxLimit     int `yaml:"max_limit" json:"max_limit"` // hard safety bound; enforced limit in observe mode

	// Congestion signals.
	LatencyTarget     time.Duration `yaml:"latency_target" json:"latency_target"`         // absolute guard on the window percentile
	LatencyPercentile float64       `yaml:"latency_percentile" json:"latency_percentile"` // e.g. 0.9
	MaxErrorRatio     float64       `yaml:"max_error_ratio" json:"max_error_ratio"`       // upstream errors+timeouts / samples

	// Sampling windows: a window closes when it has MinSamples and MinDuration,
	// or when MaxDuration expires (then with too few samples it is "insufficient").
	MinSamples  int           `yaml:"min_samples" json:"min_samples"`
	MinDuration time.Duration `yaml:"min_duration" json:"min_duration"`
	MaxDuration time.Duration `yaml:"max_duration" json:"max_duration"`

	Cooldown       time.Duration `yaml:"cooldown" json:"cooldown"`                 // after a decrease: no increase, no further decrease
	StaleAfter     time.Duration `yaml:"stale_after" json:"stale_after"`           // no samples → telemetry stale (hold)
	IdleResetAfter time.Duration `yaml:"idle_reset_after" json:"idle_reset_after"` // stale this long → return to initial limit (0 = never)

	AIMD     AIMDConfig     `yaml:"aimd" json:"aimd"`
	Gradient GradientConfig `yaml:"gradient" json:"gradient"`
}

type AIMDConfig struct {
	Increase             int     `yaml:"increase" json:"increase"`                             // additive step per healthy, utilised window
	DecreaseFactor       float64 `yaml:"decrease_factor" json:"decrease_factor"`               // multiplicative factor on congestion
	UtilizationThreshold float64 `yaml:"utilization_threshold" json:"utilization_threshold"`   // in-flight/limit needed as evidence for an increase
	IncreaseAfterWindows int     `yaml:"increase_after_windows" json:"increase_after_windows"` // consecutive healthy windows before increasing
}

type GradientConfig struct {
	Tolerance         float64 `yaml:"tolerance" json:"tolerance"`                     // accepted short/baseline latency ratio before shrinking
	Smoothing         float64 `yaml:"smoothing" json:"smoothing"`                     // weight of the new limit (EWMA)
	MinGradient       float64 `yaml:"min_gradient" json:"min_gradient"`               // largest single-step reduction factor
	MaxIncreaseRatio  float64 `yaml:"max_increase_ratio" json:"max_increase_ratio"`   // largest single-step increase (relative)
	BaselineUpAlpha   float64 `yaml:"baseline_up_alpha" json:"baseline_up_alpha"`     // slow upward drift of the no-load baseline
	BaselineDownAlpha float64 `yaml:"baseline_down_alpha" json:"baseline_down_alpha"` // fast downward tracking
	DecreaseFactor    float64 `yaml:"decrease_factor" json:"decrease_factor"`         // applied on errors / absolute latency guard
}

// DefaultConcurrency returns defaults for an adaptive scope whose safety bound is maxLimit.
func DefaultConcurrency(maxLimit int) ConcurrencyConfig {
	initial := min(8, maxLimit)
	return ConcurrencyConfig{
		Algorithm:         AlgorithmAIMD,
		Mode:              ModeProtect,
		InitialLimit:      initial,
		MinLimit:          min(2, initial),
		MaxLimit:          maxLimit,
		LatencyTarget:     1 * time.Second,
		LatencyPercentile: 0.9,
		MaxErrorRatio:     0.05,
		MinSamples:        20,
		MinDuration:       250 * time.Millisecond,
		MaxDuration:       5 * time.Second,
		Cooldown:          1 * time.Second,
		StaleAfter:        30 * time.Second,
		IdleResetAfter:    5 * time.Minute,
		AIMD:              AIMDConfig{Increase: 1, DecreaseFactor: 0.9, UtilizationThreshold: 0.8, IncreaseAfterWindows: 1},
		Gradient: GradientConfig{Tolerance: 1.5, Smoothing: 0.2, MinGradient: 0.5, MaxIncreaseRatio: 0.1,
			BaselineUpAlpha: 0.02, BaselineDownAlpha: 0.5, DecreaseFactor: 0.9},
	}
}

func (c ConcurrencyConfig) validate(p string, add func(string, ...any)) {
	switch c.Algorithm {
	case AlgorithmFixed, AlgorithmAIMD, AlgorithmGradient:
	default:
		add("%s: algorithm must be fixed, aimd or gradient", p)
	}
	switch c.Mode {
	case ModeProtect, ModeObserve:
	default:
		add("%s: mode must be protect or observe", p)
	}
	if c.Algorithm == AlgorithmFixed && c.Mode == ModeObserve {
		add("%s: observe mode needs an adaptive algorithm (aimd or gradient)", p)
	}
	if !(1 <= c.MinLimit && c.MinLimit <= c.InitialLimit && c.InitialLimit <= c.MaxLimit && c.MaxLimit <= MaxConcurrencyCeiling) {
		add("%s: need 1 <= min_limit (%d) <= initial_limit (%d) <= max_limit (%d) <= %d", p,
			c.MinLimit, c.InitialLimit, c.MaxLimit, MaxConcurrencyCeiling)
	}
	if c.Algorithm == AlgorithmFixed {
		return // remaining fields are unused
	}
	if c.LatencyTarget <= 0 || c.LatencyTarget > time.Hour {
		add("%s: latency_target must be in (0, 1h]", p)
	}
	if c.LatencyPercentile <= 0 || c.LatencyPercentile >= 1 {
		add("%s: latency_percentile must be in (0, 1)", p)
	}
	if c.MaxErrorRatio < 0 || c.MaxErrorRatio >= 1 {
		add("%s: max_error_ratio must be in [0, 1)", p)
	}
	if c.MinSamples < 1 || c.MinSamples > 100_000 {
		add("%s: min_samples must be in [1, 100000]", p)
	}
	if c.MinDuration <= 0 || c.MaxDuration < c.MinDuration || c.MaxDuration > time.Hour {
		add("%s: need 0 < min_duration <= max_duration <= 1h", p)
	}
	if c.Cooldown < 0 || c.StaleAfter <= c.MaxDuration || c.IdleResetAfter < 0 ||
		(c.IdleResetAfter > 0 && c.IdleResetAfter < c.StaleAfter) {
		add("%s: need cooldown >= 0, stale_after > max_duration, idle_reset_after = 0 or >= stale_after", p)
	}
	a := c.AIMD
	if a.Increase < 1 || a.DecreaseFactor <= 0 || a.DecreaseFactor >= 1 || a.UtilizationThreshold <= 0 ||
		a.UtilizationThreshold > 1 || a.IncreaseAfterWindows < 1 {
		add("%s.aimd: need increase >= 1, 0 < decrease_factor < 1, 0 < utilization_threshold <= 1, increase_after_windows >= 1", p)
	}
	g := c.Gradient
	if g.Tolerance < 1 || g.Smoothing <= 0 || g.Smoothing > 1 || g.MinGradient <= 0 || g.MinGradient >= 1 ||
		g.MaxIncreaseRatio <= 0 || g.MaxIncreaseRatio > 1 || g.BaselineUpAlpha <= 0 || g.BaselineUpAlpha >= 1 ||
		g.BaselineDownAlpha <= 0 || g.BaselineDownAlpha > 1 || g.DecreaseFactor <= 0 || g.DecreaseFactor >= 1 {
		add("%s.gradient: need tolerance >= 1, smoothing/max_increase_ratio/baseline_down_alpha in (0,1], "+
			"min_gradient/baseline_up_alpha/decrease_factor in (0,1)", p)
	}
}

func (c ConcurrencyConfig) String() string {
	return fmt.Sprintf("%s/%s [%d..%d] initial %d", c.Algorithm, c.Mode, c.MinLimit, c.MaxLimit, c.InitialLimit)
}

// DefaultAlgorithm is used when no configuration source names an algorithm.
const DefaultAlgorithm = AlgorithmGradient

// fill sets every unset (zero) field from d.
func (c *ConcurrencyConfig) fill(d ConcurrencyConfig) {
	setS := func(v *string, dv string) {
		if *v == "" {
			*v = dv
		}
	}
	setI := func(v *int, dv int) {
		if *v == 0 {
			*v = dv
		}
	}
	setF := func(v *float64, dv float64) {
		if *v == 0 {
			*v = dv
		}
	}
	setD := func(v *time.Duration, dv time.Duration) {
		if *v == 0 {
			*v = dv
		}
	}
	setS(&c.Algorithm, d.Algorithm)
	setS(&c.Mode, d.Mode)
	setI(&c.MaxLimit, d.MaxLimit)
	setD(&c.LatencyTarget, d.LatencyTarget)
	setF(&c.LatencyPercentile, d.LatencyPercentile)
	setF(&c.MaxErrorRatio, d.MaxErrorRatio)
	setI(&c.MinSamples, d.MinSamples)
	setD(&c.MinDuration, d.MinDuration)
	setD(&c.MaxDuration, d.MaxDuration)
	setD(&c.Cooldown, d.Cooldown)
	setD(&c.StaleAfter, d.StaleAfter)
	setD(&c.IdleResetAfter, d.IdleResetAfter)
	setI(&c.AIMD.Increase, d.AIMD.Increase)
	setF(&c.AIMD.DecreaseFactor, d.AIMD.DecreaseFactor)
	setF(&c.AIMD.UtilizationThreshold, d.AIMD.UtilizationThreshold)
	setI(&c.AIMD.IncreaseAfterWindows, d.AIMD.IncreaseAfterWindows)
	g, dg := &c.Gradient, d.Gradient
	setF(&g.Tolerance, dg.Tolerance)
	setF(&g.Smoothing, dg.Smoothing)
	setF(&g.MinGradient, dg.MinGradient)
	setF(&g.MaxIncreaseRatio, dg.MaxIncreaseRatio)
	setF(&g.BaselineUpAlpha, dg.BaselineUpAlpha)
	setF(&g.BaselineDownAlpha, dg.BaselineDownAlpha)
	setF(&g.DecreaseFactor, dg.DecreaseFactor)
}

// resolve completes a (possibly partial) controller configuration whose safety
// bound defaults to maxLimit. A fixed controller enforces max_limit.
func resolve(src *ConcurrencyConfig, maxLimit int) ConcurrencyConfig {
	var c ConcurrencyConfig
	if src != nil {
		c = *src
	}
	if c.MaxLimit == 0 {
		c.MaxLimit = maxLimit
	}
	if c.Algorithm == "" {
		c.Algorithm = DefaultAlgorithm
	}
	d := DefaultConcurrency(c.MaxLimit)
	if c.Algorithm == AlgorithmFixed {
		c.InitialLimit, c.MinLimit = c.MaxLimit, c.MaxLimit
	}
	if c.InitialLimit == 0 {
		c.InitialLimit = min(d.InitialLimit, c.MaxLimit)
	}
	if c.MinLimit == 0 {
		c.MinLimit = min(d.MinLimit, c.InitialLimit)
	}
	c.fill(d)
	return c
}

// UpstreamConcurrency returns the effective controller configuration of upstream i.
// Precedence: upstreams[i].concurrency → limits.concurrency → defaults;
// max_limit defaults to upstreams[i].max_concurrency (itself defaulting to limits.max_concurrency).
func (c *Config) UpstreamConcurrency(i int) ConcurrencyConfig {
	u := c.Upstreams[i]
	src := u.Concurrency
	if src == nil {
		src = c.Limits.Concurrency
	}
	maxLimit := u.MaxConcurrency
	if maxLimit == 0 {
		maxLimit = c.Limits.MaxConcurrency
	}
	return resolve(src, maxLimit)
}

// RouteConcurrency returns the effective controller configuration of route i,
// or nil when the route has no own concurrency scope.
func (c *Config) RouteConcurrency(i int) *ConcurrencyConfig {
	r := c.Routes[i]
	switch {
	case r.Concurrency != nil:
		maxLimit := r.MaxConcurrency
		if maxLimit == 0 {
			maxLimit = c.Limits.MaxConcurrency
		}
		cc := resolve(r.Concurrency, maxLimit)
		return &cc
	case r.MaxConcurrency > 0:
		cc := resolve(&ConcurrencyConfig{Algorithm: AlgorithmFixed}, r.MaxConcurrency)
		return &cc
	}
	return nil
}
