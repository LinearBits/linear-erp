package jobs

import (
	"testing"
	"time"
)

func TestNormalizeRunnerConfig_Defaults(t *testing.T) {
	cfg := normalizeRunnerConfig(RunnerConfig{})
	if cfg.LaunchStagger <= 0 || cfg.RestartBackoffMin <= 0 || cfg.RestartBackoffMax <= 0 || cfg.StableRunReset <= 0 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

// GAP-120: when max backoff is lower than min backoff the normalizer must clamp
// max up to min rather than leaving an inverted range that would cause
// exponential back-off to never advance.
func TestNormalizeRunnerConfig_MaxBackoffClampsToMin(t *testing.T) {
	cfg := normalizeRunnerConfig(RunnerConfig{
		RestartBackoffMin: 5 * time.Second,
		RestartBackoffMax: 1 * time.Second, // intentionally lower than min
	})
	if cfg.RestartBackoffMax < cfg.RestartBackoffMin {
		t.Fatalf("max backoff %v is still less than min backoff %v after normalization", cfg.RestartBackoffMax, cfg.RestartBackoffMin)
	}
}

func TestNewRunnerWithConfig_PreservesExplicitValues(t *testing.T) {
	r := NewRunnerWithConfig(RunnerConfig{
		LaunchStagger:     25 * time.Millisecond,
		RestartBackoffMin: 2 * time.Second,
		RestartBackoffMax: 4 * time.Second,
		StableRunReset:    90 * time.Second,
	})
	if r.config.LaunchStagger != 25*time.Millisecond || r.config.RestartBackoffMin != 2*time.Second {
		t.Fatalf("unexpected config: %+v", r.config)
	}
}
