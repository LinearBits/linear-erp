package scripting

import (
	"context"
	"time"
)

// SandboxConfig captures the resource policy for a single JS sandbox runtime.
type SandboxConfig struct {
	Timeout          time.Duration
	MemoryLimitBytes uint64
	MaxScriptBytes   int
	CallStackSize    int
	PollInterval     time.Duration
}

// DefaultSandboxConfig returns the package's canonical sandbox policy.
func DefaultSandboxConfig() SandboxConfig {
	return SandboxConfig{
		Timeout:          DefaultTimeoutMs * time.Millisecond,
		MemoryLimitBytes: DefaultMemoryLimitBytes,
		MaxScriptBytes:   MaxScriptBytes,
		CallStackSize:    MaxCallStackSize,
		PollInterval:     memoryPollInterval,
	}
}

func (cfg SandboxConfig) normalized() SandboxConfig {
	defaults := DefaultSandboxConfig()
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaults.Timeout
	}
	if cfg.MemoryLimitBytes == 0 {
		cfg.MemoryLimitBytes = defaults.MemoryLimitBytes
	}
	if cfg.MaxScriptBytes <= 0 {
		cfg.MaxScriptBytes = defaults.MaxScriptBytes
	}
	if cfg.CallStackSize <= 0 {
		cfg.CallStackSize = defaults.CallStackSize
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = defaults.PollInterval
	}
	return cfg
}

// WithSandboxConfig applies an explicit runtime policy in one option.
func WithSandboxConfig(cfg SandboxConfig) Option {
	return func(e *JSExecutor) {
		cfg = cfg.normalized()
		e.Timeout = cfg.Timeout
		e.MemoryLimitBytes = cfg.MemoryLimitBytes
		e.maxScriptBytes = cfg.MaxScriptBytes
		e.callStackSize = cfg.CallStackSize
		e.pollInterval = cfg.PollInterval
	}
}

func (e *JSExecutor) sandboxConfig() SandboxConfig {
	return SandboxConfig{
		Timeout:          e.Timeout,
		MemoryLimitBytes: e.MemoryLimitBytes,
		MaxScriptBytes:   e.maxScriptBytes,
		CallStackSize:    e.callStackSize,
		PollInterval:     e.pollInterval,
	}.normalized()
}

func executionTimeout(ctx context.Context, base time.Duration) time.Duration {
	timeout := base
	if dl, ok := ctx.Deadline(); ok {
		if remaining := time.Until(dl); remaining < timeout {
			timeout = remaining
		}
	}
	return timeout
}
