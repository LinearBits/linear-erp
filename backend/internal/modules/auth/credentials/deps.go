// Package credentials verifies and changes the secrets users prove
// themselves with: passwords, emailed tokens, POS PINs and badges, and
// manager approvals.
package credentials

import (
	"context"
	"sync"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// RateLimiter throttles credential attempts.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// Lockout is the per-email login failure budget. It is configured only
// where Redis is available.
type Lockout interface {
	Check(ctx context.Context, email string) error
	RecordFailure(ctx context.Context, email string)
}

// Sessions revokes a user's outstanding tokens after a credential change.
type Sessions interface {
	RevokeAllUserCredentials(ctx context.Context, userID string) error
}

// MFA checks a manager's authenticator code.
type MFA interface {
	TwoFactorEnabled(ctx context.Context, user *types.User, tenantID string) bool
	VerifyToken(ctx context.Context, user *types.User, tenantID, token string) bool
}

// Deps are the collaborators of [Service]. All but Lockout and Email are
// required; without Email, flows that send mail report that email is not
// configured.
type Deps struct {
	Users      authrepo.UserRepository
	Tokens     TokenStore
	Email      *platformemail.Service
	AppBaseURL string
	// AppBaseDomain is the domain workspaces are served under (APP_BASE_DOMAIN).
	AppBaseDomain string
	// Tenants names a workspace's host, for links into the workspace.
	Tenants     plugincaps.SystemLookupPort
	CORSOrigins []string
	Sessions    Sessions
	MFA         MFA
	RateLimiter RateLimiter
	Lockout     Lockout
	Audit       platformaudit.Writer
	CRUD        plugincaps.CRUDPort
	HR          plugincaps.HRLookupPort
	Registry    pluginkit.ServiceRegistry
	// PINFingerprintKeys key the digests that keep till PINs unique per
	// company (pinFingerprints), the one new PINs are stored under first;
	// without any, PINs are not checked for reuse.
	PINFingerprintKeys [][]byte
}

// Service implements the credential flows.
type Service struct {
	userRepo      authrepo.UserRepository
	tokens        TokenStore
	email         *platformemail.Service
	appBaseURL    string
	appBaseDomain string
	tenants       plugincaps.SystemLookupPort
	corsOrigins   []string
	sessions      Sessions
	mfa           MFA
	rateLimiter   RateLimiter
	lockout       Lockout
	audit         platformaudit.Writer
	crud          plugincaps.CRUDPort
	hr            plugincaps.HRLookupPort
	registry      pluginkit.ServiceRegistry
	pinKeys       [][]byte
	// bg tracks email sends so Drain can wait for them at shutdown.
	bg sync.WaitGroup
}

// NewService constructs a [Service].
func NewService(d Deps) *Service {
	return &Service{
		userRepo:      d.Users,
		tokens:        d.Tokens,
		email:         d.Email,
		appBaseURL:    d.AppBaseURL,
		appBaseDomain: d.AppBaseDomain,
		tenants:       d.Tenants,
		corsOrigins:   d.CORSOrigins,
		sessions:      d.Sessions,
		mfa:           d.MFA,
		rateLimiter:   d.RateLimiter,
		lockout:       d.Lockout,
		audit:         d.Audit,
		crud:          d.CRUD,
		hr:            d.HR,
		registry:      d.Registry,
		pinKeys:       d.PINFingerprintKeys,
	}
}

// Drain blocks until background email sends finish or ctx ends.
func (s *Service) Drain(ctx context.Context) error {
	done := make(chan struct{})
	safe.GoFunc("erp.auth.credentials.drain", func() {
		defer close(done)
		s.bg.Wait()
	})
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
