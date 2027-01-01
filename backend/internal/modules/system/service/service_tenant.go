package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ProvisionTenant creates the workspace of the account that signed up, in one
// transaction:
//
//  1. The tenant and its first company.
//  2. The caller becomes tenant_admin: user_roles rows at tenant scope and
//     company scope, plus users.tenant_id / default_tenant_id /
//     default_company_id, and an employee record (HR's, through hr.accounts)
//     so they can sign in at the till with their PIN.
//  3. A main warehouse, a first POS register, the chart of accounts and
//     the default tax zone through their suites' provisioning ports.
//  4. tenant_modules rows for every is_core module and the shop's modules.
//  5. company.provisioned (through the outbox), including payroll's optional
//     country income-tax brackets.
//
// An account owns one workspace. A repeated submit of the same form finds the
// workspace the first one created and returns it.
func (s *DefaultService) ProvisionTenant(
	ctx context.Context,
	req types.ProvisionTenantRequest,
) (*types.ProvisionTenantResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ProvisionTenant")
	defer span.End()
	req.Normalize()
	if err := req.Validate(); err != nil {
		return nil, err
	}
	switch hostUnavailableReason(req.Host) {
	case "invalid":
		return nil, apperr.Validation("host must be 3 to 63 lowercase letters, digits or hyphens")
	case "reserved":
		return nil, apperr.Validation("this workspace URL is reserved; choose another")
	}
	pinHash, err := hashOwnerPOSPIN(req.OwnerPOSPIN)
	if err != nil {
		return nil, err
	}
	timezone := req.Timezone
	if timezone == "" {
		timezone = "UTC"
	}

	scope := tenant.FromContext(ctx)
	userID := strings.TrimSpace(scope.UserID)
	// A platform operator provisions a workspace for the owner it names,
	// never for itself: a workspace with no owner has nobody to run it.
	ownerID := userID
	operator := scope.IsSuperAdmin()
	if operator {
		ownerID = ""
		if req.OwnerEmail == "" {
			return nil, apperr.Validation("owner_email is required: name who will own the workspace")
		}
	}
	ws := repository.NewWorkspace{
		TenantID:  uuid.NewString(),
		CompanyID: uuid.NewString(),
		Name:      req.StoreName,
		Host:      req.Host,
		Industry:  req.Industry,
		Currency:  req.Currency,
		Timezone:  timezone,
		Country:   req.Country,
		Phone:     req.Phone,
		CreatedBy: userID,

		PricesIncludeTax: *req.PricesIncludeTax,
	}
	salesTax := plugincaps.SalesTaxDefaults{Rate: *req.SalesTaxRate, Name: req.SalesTaxName(), Chosen: req.SalesTaxRateChosen()}
	var starterCodes []string
	if req.EnabledModules != nil {
		starterCodes = pluginkit.NormalizeOptionalStarterModuleCodes(req.EnabledModules)
	} else if req.Industry != "" {
		starterCodes = pluginkit.NormalizeOptionalStarterModuleCodes(pluginkit.IndustryStarterPluginIDs(req.Industry))
	}
	replay := false
	provision := func(txCtx context.Context, _ db.Tx) error {
		if operator {
			id, err := s.systemRepo.ProvisioningOwnerAccount(txCtx, req.OwnerEmail)
			if errors.Is(err, repository.ErrOwnerAccountUnavailable) {
				return apperr.Conflict("this email belongs to a platform administrator or to an account that cannot own a workspace")
			}
			if err != nil {
				return err
			}
			// The workspace is the owner's as if they had created it, so a
			// repeated submit replays it and their profile links to it.
			ownerID, ws.CreatedBy = id, id
		}
		if ownerID != "" {
			if err := s.systemRepo.LockProvisioningOwner(txCtx, ownerID); err != nil {
				return err
			}
			existing, err := s.systemRepo.FindOwnerWorkspace(txCtx, ownerID)
			if err != nil {
				return ownerConflict(err)
			}
			if existing.TenantID != "" {
				if existing.Host != req.Host {
					if operator {
						return apperr.Conflict("this owner already has a workspace")
					}
					return apperr.Conflict("you already have a workspace")
				}
				ws.TenantID, ws.CompanyID = existing.TenantID, existing.CompanyID
				replay = true
				return s.systemRepo.LinkWorkspaceOwnerProfile(txCtx, ownerID, ws.TenantID)
			}
		}
		if err := s.systemRepo.CreateWorkspace(txCtx, ws); err != nil {
			if errors.Is(err, repository.ErrHostTaken) {
				return apperr.Conflict("this workspace URL is already taken")
			}
			return err
		}
		if err := s.provisionTenantInTx(txCtx, s.systemRepo, ownerID, userID, ws.TenantID, ws.CompanyID, pinHash, salesTax, starterCodes); err != nil {
			return err
		}
		// The owner signed up before any workspace existed, so their
		// user.created could not be delivered then (an event belongs to a
		// tenant). They join one here, and the event goes out with it.
		if ownerID != "" {
			if err := events.PublishDomainEvent(txCtx, s.eventBus, s.outbox, events.UserCreated,
				ws.TenantID, ws.CompanyID, ownerID, "User", map[string]any{"role": "tenant_admin"}); err != nil {
				return err
			}
		}
		return events.PublishDomainEvent(txCtx, s.eventBus, s.outbox, events.CompanyProvisioned,
			ws.TenantID, ws.CompanyID, ws.CompanyID, "Company", map[string]any{
				"sales_tax_rate":        salesTax.Rate,
				"sales_tax_name":        salesTax.Name,
				"sales_tax_rate_chosen": salesTax.Chosen,
				"country":               ws.Country,
				"currency":              ws.Currency,
			})
	}
	for {
		err = db.WithReadCommittedTx(ctx, s.txMgr, provision)
		if !errors.Is(err, repository.ErrWorkspaceProvisioningInProgress) {
			break
		}
		// Wait outside the transaction so concurrent submits leave connections
		// available for the provisioning request and other work.
		if err := safe.SleepContext(ctx, 25*time.Millisecond); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, s.LogDomainError(ctx, "provision", err)
	}
	if ownerID != "" && !replay {
		s.sendWorkspaceWelcome(ctx, ownerID, ws)
	}

	return &types.ProvisionTenantResponse{
		Success:   true,
		TenantID:  ws.TenantID,
		CompanyID: ws.CompanyID,
		Host:      ws.Host,
		Status:    "provisioned",
	}, nil
}

// provisionTenantInTx fills a workspace CreateWorkspace has just inserted.
// ownerID is the account that becomes its tenant_admin; "" when a platform
// operator provisions it.
func (s *DefaultService) provisionTenantInTx(
	ctx context.Context,
	prov repository.Provisioning,
	ownerID, createdBy, tenantID, companyID, ownerPINHash string,
	salesTax plugincaps.SalesTaxDefaults,
	starterModuleCodes []string,
) error {
	if ownerID != "" {
		if err := s.promoteWorkspaceOwner(ctx, prov, ownerID, tenantID, companyID); err != nil {
			return err
		}
		if err := prov.LinkWorkspaceOwnerProfile(ctx, ownerID, tenantID); err != nil {
			return err
		}
		if err := s.ensureOwnerEmployee(ctx, prov, ownerID, tenantID, companyID, ownerPINHash); err != nil {
			return err
		}
	}
	if err := s.provisionCompanyDefaults(ctx, tenantID, companyID, createdBy, salesTax); err != nil {
		return err
	}
	// The plan and industry/explicit starter modules go first: the core seed
	// only fills modules without a row, so chosen optional apps stay on instead
	// of seeding off.
	if err := prov.ApplyPlanModules(ctx, tenantID, "", createdBy); err != nil {
		return err
	}
	if len(starterModuleCodes) > 0 {
		if err := prov.EnableStarterTenantModules(ctx, tenantID, starterModuleCodes, createdBy); err != nil {
			return err
		}
	}
	if err := prov.SeedCoreTenantModules(ctx, tenantID, createdBy); err != nil {
		return err
	}
	return prov.SeedCompanyModules(ctx, tenantID, companyID, createdBy)
}

// ownerConflict reports an account that cannot own a workspace as a conflict.
func ownerConflict(err error) error {
	if errors.Is(err, repository.ErrOwnerTenantConflict) {
		return apperr.Conflict("workspace owner belongs to another tenant")
	}
	return err
}

// ownerPINCost matches the cost auth hashes employee PINs with.
const ownerPINCost = 12

// hashOwnerPOSPIN validates the owner's till PIN (4 to 8 digits, as auth
// requires when a PIN is changed) and hashes it; an empty PIN hashes to "".
func hashOwnerPOSPIN(pin string) (string, error) {
	pin = strings.TrimSpace(pin)
	if pin == "" {
		return "", nil
	}
	if len(pin) < 4 || len(pin) > 8 {
		return "", apperr.Validation("owner_pos_pin must be 4 to 8 digits")
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return "", apperr.Validation("owner_pos_pin must contain only digits")
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), ownerPINCost)
	if err != nil {
		return "", fmt.Errorf("hash owner till PIN: %w", err)
	}
	return string(hash), nil
}

// promoteWorkspaceOwner makes the signup user the tenant_admin of the freshly
// created workspace. Idempotent: existing role rows / already-set user fields
// are left untouched.
func (s *DefaultService) promoteWorkspaceOwner(
	ctx context.Context,
	prov repository.Provisioning,
	userID, tenantID, companyID string,
) error {
	// Attach the user to the tenant. Only fill empty fields so re-running
	// provisioning (or a user who already belongs to a tenant) is a no-op.
	if err := prov.AttachOwnerToTenant(ctx, userID, tenantID, companyID); err != nil {
		return ownerConflict(err)
	}

	now := time.Now().UTC()

	// Tenant-scoped tenant_admin role (company_id NULL → applies to the whole
	// workspace, including companies created later).
	if err := prov.EnsureTenantAdminRoleTenantScope(ctx, userID, tenantID, now); err != nil {
		return err
	}

	// Company-scoped row — feeds the JWT companies claim (GetUserCompaniesForJWT
	// only counts company_id IS NOT NULL rows), so the owner sees the company
	// in the company hub / switcher.
	if err := prov.EnsureCompanyAdminRoleCompanyScope(ctx, userID, tenantID, companyID, now); err != nil {
		return err
	}
	return nil
}

// hostLabelPattern: lowercase DNS label — alphanumeric with inner hyphens.
var hostLabelPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// hostUnavailableReason is "invalid" or "reserved" for a subdomain label no
// workspace may use, and "" for one that may be claimed if it is free.
func hostUnavailableReason(host string) string {
	if len(host) < 3 || len(host) > 63 || !hostLabelPattern.MatchString(host) {
		return "invalid"
	}
	if tenant.IsReservedHost(host) {
		return "reserved"
	}
	return ""
}

// CheckTenantHostAvailability reports whether a workspace subdomain can be
// claimed during signup/onboarding. Public (anti-enumeration is not a concern:
// workspace hosts are not secret) — returns {available, reason} where reason
// is one of "invalid", "reserved", "taken".
func (s *DefaultService) CheckTenantHostAvailability(
	ctx context.Context,
	req types.CheckTenantHostAvailabilityRequest,
) (*types.CheckTenantHostAvailabilityResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CheckTenantHostAvailability")
	defer span.End()
	host := strings.TrimSpace(strings.ToLower(req.Host))
	if reason := hostUnavailableReason(host); reason != "" {
		return &types.CheckTenantHostAvailabilityResponse{Available: false, Reason: reason}, nil
	}

	existing, err := s.systemRepo.GetTenantByHosts(ctx, []string{host})
	if err != nil {
		return nil, s.LogDomainError(ctx, "check_host", err)
	}
	if existing != nil {
		return &types.CheckTenantHostAvailabilityResponse{Available: false, Reason: "taken"}, nil
	}
	return &types.CheckTenantHostAvailabilityResponse{Available: true}, nil
}
