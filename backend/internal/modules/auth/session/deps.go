package session

import (
	"context"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/authevents"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Identity holds tenant/role fields resolved during login, refresh, or company switch.
type Identity struct {
	TenantID     string
	CompanyID    string
	Role         string
	BaseRoleType string
	EmployeeID   string
	RoleID       string
	// WarehouseIDs limits Role to these branches and Others are the further
	// roles held in the company (see authrepo.ResolvedRoleIdentity).
	WarehouseIDs []string
	Others       []tenant.RoleGrant
	Companies    []claims.CompanyClaim
	// SessionID is the sign-in the tokens continue (the refresh-token
	// family); empty starts a new one.
	SessionID string
}

// LoginRedirect is the resolved post-login navigation target.
type LoginRedirect struct {
	URL     string
	Surface string
}

// Lockout defines the rate/lockout checking contract for login attempts.
type Lockout interface {
	Check(ctx context.Context, email string) error
	FailureCount(ctx context.Context, email string) int
	RecordFailure(ctx context.Context, email string)
	RecordSuccess(ctx context.Context, email string)
}

// MFA is the second-factor check login runs after the password.
type MFA interface {
	TwoFactorEnabled(ctx context.Context, user *types.User, tenantID string) bool
	VerifyToken(ctx context.Context, user *types.User, tenantID, token string) bool
	// IssueEnrollmentToken mints the short-lived token that lets a user who
	// passed the password check but has no authenticator enroll one before
	// signing in. Empty when enrollment tokens are unavailable.
	IssueEnrollmentToken(ctx context.Context, user *types.User, tenantID string) string
}

// Preferences loads and saves the user's UI preferences around a session.
type Preferences interface {
	Hydrate(ctx context.Context, user *types.User)
	Sync(ctx context.Context, user *types.User, patch types.UserPreferencesPatch) error
}

// Roles reads and grants the role assignments login checks.
type Roles interface {
	FindActiveUserRole(ctx context.Context, userID, tenantID, companyID, roleType string) (map[string]any, error)
	EnsureUserRole(ctx context.Context, userID, roleType, tenantID, companyID string) error
}

// Deps are the session service's collaborators.
type Deps struct {
	JWT          pluginkit.JWTManager
	RefreshStore platformauth.RefreshTokenStore
	Users        authrepo.UserRepository
	Lockout      Lockout
	Registry     pluginkit.ServiceRegistry
	AppBaseURL   string
	Clock        pluginkit.Clock
	Events       *authevents.Publisher
	Tenants      plugincaps.SystemLookupPort
	MFA          MFA
	Preferences  Preferences
	Roles        Roles
	CRUD         plugincaps.CRUDPort
	HR           plugincaps.HRLookupPort
	Audit        platformaudit.Writer
	TxMgr        db.TxManager
	Directory    *authrepo.SessionDirectory
	// TrackSessionMinUpdateInterval throttles heartbeat writes per session.
	TrackSessionMinUpdateInterval time.Duration
}

// Service orchestrates login, refresh, OIDC login, redirect resolution, and company switch.
type Service struct {
	jwtMgr         pluginkit.JWTManager
	refreshStore   platformauth.RefreshTokenStore
	userRepo       authrepo.UserRepository
	lockout        Lockout
	registry       pluginkit.ServiceRegistry
	appBaseURL     string
	clock          pluginkit.Clock
	events         *authevents.Publisher
	tenants        plugincaps.SystemLookupPort
	mfa            MFA
	preferences    Preferences
	roles          Roles
	crud           plugincaps.CRUDPort
	hr             plugincaps.HRLookupPort
	audit          platformaudit.Writer
	txMgr          db.TxManager
	directory      *authrepo.SessionDirectory
	refreshSFGroup singleflight.Group

	trackSessionMinUpdateInterval time.Duration
	trackSessionLastWrite         sync.Map
	// bg tracks fire-and-forget goroutines (post-logout event publishing) so
	// Drain can wait for them before the DB pool and Redis client close.
	bg sync.WaitGroup
}

// now returns the current time from the injected clock, falling back to the
// real wall clock when none is wired.
func (s *Service) now(ctx context.Context) time.Time {
	if s.clock == nil {
		return time.Now()
	}
	return s.clock.Now(ctx)
}

// NewService wires session orchestration over its dependencies.
func NewService(d Deps) *Service {
	if d.RefreshStore == nil {
		panic("session: a refresh token store is required")
	}
	return &Service{
		jwtMgr:       d.JWT,
		refreshStore: d.RefreshStore,
		userRepo:     d.Users,
		lockout:      d.Lockout,
		registry:     d.Registry,
		appBaseURL:   d.AppBaseURL,
		clock:        d.Clock,
		events:       d.Events,
		tenants:      d.Tenants,
		mfa:          d.MFA,
		preferences:  d.Preferences,
		roles:        d.Roles,
		crud:         d.CRUD,
		hr:           d.HR,
		audit:        d.Audit,
		txMgr:        d.TxMgr,
		directory:    d.Directory,

		trackSessionMinUpdateInterval: d.TrackSessionMinUpdateInterval,
	}
}

// Drain blocks until background goroutines finish or ctx ends.
func (s *Service) Drain(ctx context.Context) error {
	done := make(chan struct{})
	safe.GoFunc("erp.auth.session.drain", func() {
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

func (s *Service) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.txMgr.WithTx(ctx, fn)
}

func (s *Service) logInfraError(ctx context.Context, op string, err error) error {
	return logging.LogInfraErrorAndReturn(ctx, "auth."+op+".failed", "auth.service", op, err)
}
