package jobs

import "time"

// RunnerConfig defines the runner's launch and supervision policy.
type RunnerConfig struct {
	LaunchStagger     time.Duration
	RestartBackoffMin time.Duration
	RestartBackoffMax time.Duration
	StableRunReset    time.Duration
}

func normalizeRunnerConfig(cfg RunnerConfig) RunnerConfig {
	if cfg.LaunchStagger <= 0 {
		cfg.LaunchStagger = 100 * time.Millisecond
	}
	if cfg.RestartBackoffMin <= 0 {
		cfg.RestartBackoffMin = restartBackoffMin
	}
	if cfg.RestartBackoffMax <= 0 {
		cfg.RestartBackoffMax = restartBackoffMax
	}
	if cfg.StableRunReset <= 0 {
		cfg.StableRunReset = stableRunReset
	}
	if cfg.RestartBackoffMax < cfg.RestartBackoffMin {
		cfg.RestartBackoffMax = cfg.RestartBackoffMin
	}
	return cfg
}
