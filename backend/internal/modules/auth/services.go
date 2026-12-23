package auth

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/authevents"
	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	"github.com/LinearBits/linear-erp/internal/modules/auth/duties"
	"github.com/LinearBits/linear-erp/internal/modules/auth/mfa"
	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	"github.com/LinearBits/linear-erp/internal/modules/auth/rbac"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/session"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/modules/auth/users"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// drainTimeout caps how long [Services.Drain] waits for background work.
const drainTimeout = 15 * time.Second

// Services is the auth module's composition: each concern's service, plus
// the generic CRUD services registered for auth's entities.
type Services struct {
	Users       *users.Service
	Credentials *credentials.Service
	Session     *session.Service
	MFA         *mfa.Service
	RBAC        *rbac.Service
	Duties      *duties.Service
	Preferences *preferences.Service

	// UserCRUD serves the generic User entity (with auth's create/update hooks).
	UserCRUD *crud.CompositeService
	// RoleCRUD and UserRoleCRUD serve the generic Role and UserRole entities.
	RoleCRUD         *crud.BaseService[types.Role]
	UserRoleCRUD     *crud.BaseService[types.UserRole]
	RoleTemplateCRUD *crud.CompositeService
	// UserPreferenceCRUD serves the read-only generic UserPreference entity.
	UserPreferenceCRUD *crud.BaseService[userPreference]

	userRepo    authrepo.UserRepository
	rateLimiter RateLimiter
}

// LoginLockout is the per-email login failure budget.
type LoginLockout interface {
	Check(ctx context.Context, email string) error
	FailureCount(ctx context.Context, email string) int
	RecordFailure(ctx context.Context, email string)
	RecordSuccess(ctx context.Context, email string)
}

// RateLimiter limits repeated actions such as MFA attempts.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// options are the collaborators [NewServices] callers may replace.
type options struct {
	lockout       LoginLockout
	refreshStore  platformauth.RefreshTokenStore
	emailSvc      *platformemail.Service
	rateLimiter   RateLimiter
	totpSteps     mfa.StepLedger
	authTokens    credentials.TokenStore
	companyAccess users.CompanyAccessChecker
}

// Option configures [NewServices].
type Option func(*options)

// WithLockout sets the login lockout. Without it logins are not locked out.
func WithLockout(l LoginLockout) Option {
	return func(o *options) { o.lockout = l }
}

// WithRefreshStore sets the refresh token store (in memory by default).
func WithRefreshStore(rs platformauth.RefreshTokenStore) Option {
	return func(o *options) { o.refreshStore = rs }
}

// WithEmailService sets the email service.
func WithEmailService(e *platformemail.Service) Option {
	return func(o *options) { o.emailSvc = e }
}

// WithRateLimiter sets the rate limiter.
func WithRateLimiter(rl RateLimiter) Option {
	return func(o *options) { o.rateLimiter = rl }
}

// WithAuthTokenStore sets the store for password-reset and email-verification
// tokens.
func WithAuthTokenStore(st credentials.TokenStore) Option {
	return func(o *options) { o.authTokens = st }
}

// WithCompanyAccess sets the checker used when provisioning users into a
// specific company.
func WithCompanyAccess(c users.CompanyAccessChecker) Option {
	return func(o *options) { o.companyAccess = c }
}

// NewServices builds the auth services over deps and the user store.
func NewServices(deps pluginkit.ServiceDeps, userRepo authrepo.UserRepository, opts ...Option) *Services {
	o := options{
		companyAccess: deps.CompanyAccess,
		rateLimiter:   resilience.NewRateLimiter(deps.Redis),
		totpSteps:     mfa.NewPostgresStepLedger(deps.DB),
		authTokens:    credentials.NewPostgresTokenStore(deps.DB),
	}
	for _, opt := range opts {
		opt(&o)
	}
	if o.refreshStore == nil {
		// Without Redis (local development and tests; staging and
		// production require it) sessions live in this process.
		o.refreshStore = platformauth.NewMemoryRefreshTokenStore()
	}
	auditWriter := deps.Audit

	userCRUD := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:    "User",
		Module:        "auth",
		DefaultStatus: "active",
		Validators:    crud.RequireFields("email"),
		SearchFields:  []string{"full_name", "email", "id"},
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			if err := users.NormalizeUserCreate(ctx, data); err != nil {
				return err
			}
			return users.PrepareGenericUserCreate(ctx, data)
		},
		BeforeUpdate: crud.UpdateHookFromHook(users.NormalizeUserUpdate),
	}, deps)
	userRoleConfig := crud.EntityConfigFor("UserRole", "auth")
	userRoleConfig.BeforeCreate = users.PrepareGenericUserRoleCreate
	crudPort := deps.CRUD

	trackSessionInterval := 20 * time.Second
	if deps.Config.TrackSessionMinUpdateSec > 0 {
		trackSessionInterval = time.Duration(deps.Config.TrackSessionMinUpdateSec) * time.Second
	}
	hrLookup := pluginkit.HRLookupFromRegistry(deps.Registry)
	hrAccounts := pluginkit.NewPort(deps.Registry, pluginkit.HRAccountsCapability)
	systemLookup := pluginkit.SystemLookupFromRegistry(deps.Registry)

	s := &Services{
		UserCRUD:           userCRUD,
		RoleCRUD:           newRoleService(deps),
		UserRoleCRUD:       crud.NewBaseServiceFromDeps[types.UserRole](userRoleConfig, deps),
		RoleTemplateCRUD:   newRoleTemplateService(deps),
		UserPreferenceCRUD: newUserPreferenceService(deps),
		Preferences:        preferences.NewService(userRepo),
		userRepo:           userRepo,
		rateLimiter:        o.rateLimiter,
	}
	s.MFA = mfa.NewService(mfa.Deps{
		Users:       userRepo,
		Preferences: s.Preferences,
		Secrets:     secretbox.NewWithRotation(deps.Config.EncryptionKey, deps.Config.EncryptionKeysPrevious, "mfa-secrets"),
		Steps:       o.totpSteps,
		Audit:       auditWriter,
	})
	s.RBAC = rbac.NewService(rbac.Deps{
		Directory:       authrepo.NewRoleAssignmentDirectory(deps.DB),
		AccessSummaries: authrepo.NewUserAccessSummary(deps.DB),
		CRUD:            crudPort,
		Users:           userRepo,
		TxMgr:           deps.TxMgr,
		Audit:           auditWriter,
		Tokens:          deps.JWT,
	})
	s.Duties = duties.New(deps.DB, deps.TxMgr, crudPort)
	s.Session = session.NewService(session.Deps{
		JWT:          deps.JWT,
		RefreshStore: o.refreshStore,
		Users:        userRepo,
		Lockout:      o.lockout,
		Registry:     deps.Registry,
		AppBaseURL:   deps.Config.AppBaseURL,
		Clock:        deps.Clock,
		Events:       newAuthPublisher(deps, userCRUD.EventBus(), userCRUD.Outbox()),
		Tenants:      systemLookup,
		MFA:          s.MFA,
		Preferences:  s.Preferences,
		Roles:        s.RBAC,
		CRUD:         crudPort,
		HR:           hrLookup,
		Audit:        auditWriter,
		TxMgr:        deps.TxMgr,

		Directory:                     authrepo.NewSessionDirectory(deps.DB, hrAccounts.Resolve),
		TrackSessionMinUpdateInterval: trackSessionInterval,
	})
	s.Credentials = credentials.NewService(credentials.Deps{
		Users:         userRepo,
		Tokens:        o.authTokens,
		Email:         o.emailSvc,
		AppBaseURL:    deps.Config.AppBaseURL,
		AppBaseDomain: deps.Config.AppBaseDomain,
		Tenants:       systemLookup,
		CORSOrigins:   deps.Config.CORSOrigins,
		Sessions:      s.Session,
		MFA:           s.MFA,
		RateLimiter:   o.rateLimiter,
		Lockout:       o.lockout,
		Audit:         auditWriter,
		CRUD:          crudPort,
		HR:            hrLookup,
		Registry:      deps.Registry,

		PINFingerprintKeys: secretbox.DeriveKeys(deps.Config.EncryptionKey, deps.Config.EncryptionKeysPrevious, credentials.PINFingerprintPurpose),
	})
	s.Users = users.NewService(users.Deps{
		Users:         userRepo,
		CRUD:          crudPort,
		HR:            hrLookup,
		HRAccounts:    hrAccounts.Resolve,
		System:        systemLookup,
		Preferences:   s.Preferences,
		Security:      s.MFA,
		Roles:         s.RBAC,
		Sessions:      s.Session,
		Verifier:      s.Credentials,
		Outbox:        userCRUD,
		CompanyAccess: o.companyAccess,
		JWT:           deps.JWT,
		RefreshStore:  o.refreshStore,
		TxMgr:         deps.TxMgr,
		Audit:         auditWriter,
		Email:         o.emailSvc,
	})
	return s
}

// Drain blocks until the session and credential background work (event
// publishing, email sends) has finished, for at most 15 seconds. Call it
// during graceful shutdown before closing DB and Redis.
func newAuthPublisher(deps pluginkit.ServiceDeps, bus *events.Bus, outbox events.OutboxWriter) *authevents.Publisher {
	p := authevents.NewPublisher(bus, outbox)
	if deps.Config.AppEnv.IsProductionLike() {
		p.RequireOutbox()
	}
	return p
}

func (s *Services) Drain(ctx context.Context) error {
	drainCtx, cancel := context.WithTimeout(ctx, drainTimeout)
	defer cancel()

	done := make(chan struct{})
	safe.Go(drainCtx, "erp.auth.services.drain", func(ctx context.Context) {
		defer close(done)
		_ = s.Credentials.Drain(ctx)
		_ = s.Session.Drain(ctx)
	})
	select {
	case <-done:
		return drainCtx.Err()
	case <-drainCtx.Done():
		if drainCtx.Err() == context.DeadlineExceeded {
			logging.InfraEvent(ctx, slog.LevelError, "auth.drain.timeout_leaked_goroutines",
				slog.String("module", "auth"),
				slog.String("timeout", drainTimeout.String()),
			)
		}
		return drainCtx.Err()
	}
}
