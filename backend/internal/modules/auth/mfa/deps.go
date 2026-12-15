// Package mfa owns TOTP authenticators: enrollment, code verification with
// replay protection, and the login-time enrollment token.
package mfa

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// RateLimiter throttles code attempts and claims TOTP steps in Redis.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// strictRateLimiter is a limiter that reports a Redis failure instead of
// hiding it behind a fail-closed "not allowed".
type strictRateLimiter interface {
	TryAllow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// StepLedger durably records consumed TOTP time-steps. Claim reports false
// when the (user, step) pair was already recorded.
type StepLedger interface {
	Claim(ctx context.Context, userID, tenantID string, step int64) (bool, error)
}

// Deps are the collaborators of [Service]. All are required.
type Deps struct {
	Users       authrepo.UserRepository
	Preferences *preferences.Service
	Secrets     *secretbox.Box
	RateLimiter RateLimiter
	Steps       StepLedger
	Audit       platformaudit.Writer
}

// Service manages TOTP authenticators.
type Service struct {
	users       authrepo.UserRepository
	prefs       *preferences.Service
	secrets     *secretbox.Box
	rateLimiter RateLimiter
	steps       StepLedger
	audit       platformaudit.Writer
}

// NewService constructs a [Service].
func NewService(d Deps) *Service {
	return &Service{
		users:       d.Users,
		prefs:       d.Preferences,
		secrets:     d.Secrets,
		rateLimiter: d.RateLimiter,
		steps:       d.Steps,
		audit:       d.Audit,
	}
}
