// Package users manages user accounts and the employees linked to them.
package users

import (
	"context"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// CompanyAccessChecker verifies whether a user may act within a company.
type CompanyAccessChecker interface {
	CheckUserCompanyAccess(ctx context.Context, userID, companyID, tenantID string) (bool, error)
}

// Outbox enqueues domain events in the caller's transaction.
type Outbox interface {
	PublishEventTx(ctx context.Context, eventType events.Type, tenantID, companyID, entityID string, payload map[string]any) error
}

// Roles grants the role a new or updated user is given.
type Roles interface {
	EnsureUserRole(ctx context.Context, userID, roleType, tenantID, companyID string) error
	// CheckRolesToGive refuses roles the caller may not give in the company.
	CheckRolesToGive(ctx context.Context, companyID string, roles []plugincaps.CompanyRole) ([]plugincaps.CompanyRole, error)
}

// Sessions revokes a user's tokens after a credential or status change.
type Sessions interface {
	RevokeAllUserCredentials(ctx context.Context, userID string) error
}

// EmailVerifier sends the confirmation link for a new login email.
type EmailVerifier interface {
	SendEmailVerification(ctx context.Context, userID string) error
	// VerifyAccountPassword checks an account's current password under the
	// login lockout budget.
	VerifyAccountPassword(ctx context.Context, email, password string) error
	// RevokePasswordResetLinks ends the reset and set-up links the user was
	// sent.
	RevokePasswordResetLinks(ctx context.Context, userID string) error
}

// SecuritySettings merges client security settings without touching the
// keys MFA manages.
type SecuritySettings interface {
	MergeClientSettings(ctx context.Context, user *types.User, raw json.RawMessage) (json.RawMessage, error)
	// Reset turns the user's authenticator off and drops its recovery codes.
	Reset(ctx context.Context, user *types.User) error
}

// Deps are the collaborators of [Service]. All but Email are required.
type Deps struct {
	Users         authrepo.UserRepository
	CRUD          plugincaps.CRUDPort
	HR            plugincaps.HRLookupPort
	System        plugincaps.SystemLookupPort
	Preferences   *preferences.Service
	Security      SecuritySettings
	Roles         Roles
	Sessions      Sessions
	Verifier      EmailVerifier
	Outbox        Outbox
	CompanyAccess CompanyAccessChecker
	JWT           pluginkit.JWTManager
	RefreshStore  platformauth.RefreshTokenStore
	TxMgr         db.TxManager
	Audit         platformaudit.Writer
	Email         *platformemail.Service

	// HRAccounts resolves HR's employee-account port (hr.accounts) per call;
	// nil, or HR unavailable, leaves employee records alone.
	HRAccounts func(context.Context) (plugincaps.HRAccountsPort, error)
}

// Service manages user accounts and linked employees.
type Service struct {
	userRepo      authrepo.UserRepository
	crud          plugincaps.CRUDPort
	hr            plugincaps.HRLookupPort
	hrAccounts    func(context.Context) (plugincaps.HRAccountsPort, error)
	system        plugincaps.SystemLookupPort
	prefs         *preferences.Service
	mfa           SecuritySettings
	roles         Roles
	sessions      Sessions
	verifier      EmailVerifier
	outbox        Outbox
	companyAccess CompanyAccessChecker
	jwtMgr        pluginkit.JWTManager
	refreshStore  platformauth.RefreshTokenStore
	txMgr         db.TxManager
	audit         platformaudit.Writer
	email         *platformemail.Service
}

// NewService constructs a [Service].
func NewService(d Deps) *Service {
	return &Service{
		userRepo:      d.Users,
		crud:          d.CRUD,
		hr:            d.HR,
		hrAccounts:    d.HRAccounts,
		system:        d.System,
		prefs:         d.Preferences,
		mfa:           d.Security,
		roles:         d.Roles,
		sessions:      d.Sessions,
		verifier:      d.Verifier,
		outbox:        d.Outbox,
		companyAccess: d.CompanyAccess,
		jwtMgr:        d.JWT,
		refreshStore:  d.RefreshStore,
		txMgr:         d.TxMgr,
		audit:         d.Audit,
		email:         d.Email,
	}
}
