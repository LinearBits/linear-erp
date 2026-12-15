package commands

import (
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// StandardMiddlewareConfig configures the default command bus middleware chain.
type StandardMiddlewareConfig struct {
	Audit             audit.Writer
	Registry          pluginkit.ServiceRegistry
	Redis             *redis.Client
	IdempotencyPrefix string
	IdempotencyTTL    time.Duration
}

// StandardMiddleware returns the canonical command bus middleware order:
// authorization, idempotency, then audit.
func StandardMiddleware(cfg StandardMiddlewareConfig) []Middleware {
	return []Middleware{
		AuthorizationMiddleware(cfg.Registry),
		IdempotencyMiddleware(cfg.Redis, cfg.IdempotencyPrefix, cfg.IdempotencyTTL),
		AuditMiddleware(cfg.Audit),
	}
}

// UseStandardMiddleware replaces the bus middleware with the canonical chain.
func (b *Bus) UseStandardMiddleware(cfg StandardMiddlewareConfig) {
	b.SetMiddleware(StandardMiddleware(cfg)...)
}
