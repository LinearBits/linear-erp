package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/pkg/phone"
	"github.com/LinearBits/linear-erp/internal/platform/captcha"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var errPhoneTaken = apperr.Conflict("an account with this phone number already exists; sign in or use another number").
	WithDetails(map[string]any{"field": "phone", "reason": "phone_taken"})

var errEmailTaken = apperr.Conflict("an account with this email already exists; sign in or reset your password").
	WithDetails(map[string]any{"field": "email", "reason": "email_taken"})

// signupFields maps the leading word of a request validation message to the
// form field it is about, so the signup form can show it under that field.
var signupFields = []struct{ prefix, field string }{
	{"name", "full_name"},
	{"email", "email"},
	{"password", "password"},
	{"phone", "phone"},
}

// withSignupField tags a validation error with the signup field it names
// ({"field": ...} in details, the convention the auth forms read).
func withSignupField(err error) error {
	var ae *apperr.AppError
	if !errors.As(err, &ae) || ae.Details != nil || ae.Code != apperr.CodeValidation {
		return err
	}
	msg := strings.ToLower(ae.Message)
	for _, f := range signupFields {
		if strings.HasPrefix(msg, f.prefix) {
			return ae.WithDetails(map[string]any{"field": f.field})
		}
	}
	return err
}

// PublicRegisterCustomer is anonymous self-signup, behind the CAPTCHA.
//
// On a tenant host the account is a store customer: a customer row in the
// named company plus a customer login, created together. On the apex domain
// the account is a workspace owner (setup_admin) who must confirm their email
// before signing in to onboard a tenant; signup fails when no confirmation
// email can be sent.
func (s *DefaultService) PublicRegisterCustomer(ctx context.Context, req types.PublicRegisterCustomerRequest) (types.PublicRegisterCustomerResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.PublicRegisterCustomer")
	defer span.End()

	req.Normalize()
	if err := req.Validate(); err != nil {
		return types.PublicRegisterCustomerResponse{}, withSignupField(err)
	}
	if s.cfg.AppEnv.IsProductionLike() && (s.captcha == nil || !s.captcha.Enabled()) {
		return types.PublicRegisterCustomerResponse{}, captcha.ErrRequired()
	}
	if err := s.captcha.Verify(ctx, req.TurnstileToken, ""); err != nil {
		return types.PublicRegisterCustomerResponse{}, err
	}

	ctx, mode, err := s.signupTarget(ctx)
	if err != nil {
		return types.PublicRegisterCustomerResponse{}, err
	}
	var user *plugincaps.AuthServiceUser
	switch mode {
	case tenant.SignupModeCustomer:
		user, err = s.registerStoreCustomer(ctx, tenant.FromContext(ctx).TenantID, req)
	case tenant.SignupModeTenantBootstrap:
		user, err = s.registerWorkspaceOwner(ctx, req)
	default:
		err = apperr.Forbidden("signup is not available on this host")
	}
	if err != nil {
		return types.PublicRegisterCustomerResponse{}, withSignupField(publicpage.ForVisitor(err))
	}

	logging.LogSecurityEvent(ctx, slog.LevelInfo, "system.public_registration.succeeded", "public_signup_complete",
		slog.String("user_id", user.ID),
		slog.String("signup_mode", mode),
	)
	return types.PublicRegisterCustomerResponse{
		UserID:               user.ID,
		Email:                req.Email,
		VerificationRequired: mode == tenant.SignupModeTenantBootstrap,
	}, nil
}

// signupTarget decides what a public signup creates. A store host makes a
// customer of that store. A host that names no store makes a workspace owner,
// unless the page names its store in X-Tenant-Hint (a store page calling the
// API on another host): then the signup, and only it, runs as that store's.
// A hint naming no store is refused rather than turned into an owner.
func (s *DefaultService) signupTarget(ctx context.Context) (context.Context, string, error) {
	scope := tenant.FromContext(ctx)
	hint := tenant.SignupHintFromContext(ctx)
	if scope.SignupMode != tenant.SignupModeTenantBootstrap || hint == "" {
		return ctx, scope.SignupMode, nil
	}
	store, err := s.systemRepo.GetTenantByHosts(ctx, []string{hint})
	if err != nil {
		return ctx, "", err
	}
	if store == nil || strings.TrimSpace(store.ID) == "" {
		return ctx, "", apperr.Validation("this store does not accept signups")
	}
	scope.TenantID = store.ID
	scope.SignupMode = tenant.SignupModeCustomer
	return tenant.WithScope(ctx, scope), tenant.SignupModeCustomer, nil
}

func (s *DefaultService) registerStoreCustomer(ctx context.Context, tenantID string, req types.PublicRegisterCustomerRequest) (*plugincaps.AuthServiceUser, error) {
	if tenantID == "" || req.CompanyID == "" {
		return nil, apperr.Validation("use the store's signup link to create a customer account")
	}
	scope := tenant.FromContext(ctx)
	scope.CompanyID = req.CompanyID
	ctx = rulehooks.WithVia(tenant.WithScope(ctx, scope), rulehooks.ViaOnline)
	var user *plugincaps.AuthServiceUser
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		// A suspended workspace takes no signups: its users cannot sign in.
		var active bool
		err := s.dbPool.QueryRow(ctx, `
			SELECT c.is_active AND t.is_active
			  FROM companies c
			  JOIN tenants t ON t.id = c.tenant_id AND t.deleted_at IS NULL
			 WHERE c.id = $1 AND c.tenant_id = $2 AND c.deleted_at IS NULL
			   AND NOT COALESCE(c.archived, false) AND NOT COALESCE(t.archived, false)`,
			req.CompanyID, tenantID,
		).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
			return apperr.Validation("this store does not accept signups")
		}
		if err != nil {
			return err
		}

		// The store's customer records are the customers module's
		// (customers.signup); a store without it takes no customer signups.
		customers, ok, err := pluginkit.ResolveOptional(ctx, s.registry, pluginkit.CustomerSignupCapability)
		if err != nil {
			return err
		}
		if !ok {
			return apperr.Validation("this store does not accept signups")
		}
		taken, err := customers.CustomerEmailTaken(ctx, tenantID, req.CompanyID, req.Email)
		if err != nil {
			return err
		}
		if taken {
			return errEmailTaken
		}

		customerID := uuid.NewString()
		// The profile, the barcode lookup and the welcome email show it.
		number, err := docnumber.NextFormatted(ctx, nil, tenantID, req.CompanyID, docnumber.CustomerSeries, docnumber.CustomerPrefix)
		if err != nil {
			return err
		}
		customer, err := s.Repo().Create(ctx, "Customer", map[string]any{
			"customer_number": number,
			"id":              customerID,
			"tenant_id":       tenantID,
			"company_id":      req.CompanyID,
			"email":           req.Email,
			"full_name":       req.FullName,
			// Stored as the customers module stores it, so the same phone
			// typed two ways is one customer (the per-company unique index).
			"phone":             phone.Normalize(req.Phone),
			"status":            "active",
			"customer_category": "default",
		})
		if err != nil {
			if apperr.IsConflict(err) && strings.TrimSpace(req.Phone) != "" {
				return errPhoneTaken
			}
			return err
		}
		if err := crud.PublishCreated(ctx, "Customer", customerID, customer); err != nil {
			return err
		}

		user, err = s.authSvc.CreateUser(ctx, plugincaps.AuthServiceCreateUserInput{
			TenantID:   tenantID,
			CompanyID:  req.CompanyID,
			Email:      req.Email,
			Password:   req.Password,
			FullName:   req.FullName,
			Mobile:     req.Phone,
			Role:       "customer",
			CustomerID: customerID,
		})
		return signupConflict(err)
	})
	return user, err
}

func (s *DefaultService) registerWorkspaceOwner(ctx context.Context, req types.PublicRegisterCustomerRequest) (*plugincaps.AuthServiceUser, error) {
	// The account has no tenant yet, so no tenant policy admits its rows. The
	// validated, CAPTCHA-checked signup writes them as the setup_admin it is
	// creating, which is the scope a tenant-less account works in.
	scope := tenant.FromContext(ctx)
	scope.Role = "setup_admin"
	ctx = tenant.WithScope(ctx, scope)
	var user *plugincaps.AuthServiceUser
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		var err error
		user, err = s.authSvc.CreateUser(ctx, plugincaps.AuthServiceCreateUserInput{
			Email:    req.Email,
			Password: req.Password,
			FullName: req.FullName,
			Mobile:   req.Phone,
			Role:     "setup_admin",
		})
		if err != nil {
			return signupConflict(err)
		}
		// Inside the transaction: no confirmation email, no account.
		return s.authSvc.SendEmailVerification(ctx, user.ID)
	})
	return user, err
}

// signupConflict reports a duplicate login as a plain conflict.
func signupConflict(err error) error {
	if err != nil && apperr.IsConflict(err) {
		return errEmailTaken
	}
	return err
}
