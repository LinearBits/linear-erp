package features

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyFlagsSettingKey is the CompanySettings row that holds a company's
// feature flags as {flag: bool}. It is the one store for flags: the backend
// reader (companyFlags) and the tenant app's FeatureFlagContext both read it,
// and Service writes it.
const companyFlagsSettingKey = "feature_flags"

// maxTenantCompanies bounds the company fan-out of one flag write.
const maxTenantCompanies = 1000

// settingsStore is the entity access flags need; the CRUD port and the entity
// repository both satisfy it.
type settingsStore interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
	Create(ctx context.Context, entity string, payload map[string]any) (map[string]any, error)
	Update(ctx context.Context, entity string, id string, payload map[string]any) (map[string]any, error)
}

// Service reads and writes a tenant's feature flags in the CompanySettings
// "feature_flags" rows of its companies.
type Service struct {
	repo settingsStore
}

// NewService creates a feature flag Service.
func NewService(repo settingsStore) *Service {
	return &Service{repo: repo}
}

// Stop is kept for the owner's shutdown hook; the service holds no resources.
func (s *Service) Stop() {}

// ValidateCompanyFlags refuses a flag the app does not know, so a stale editor
// cannot write a flag that nothing reads.
func ValidateCompanyFlags(flags map[string]bool) error {
	var unknown []string
	for name := range flags {
		if _, ok := DefaultCompanyFlags[name]; !ok {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return apperr.Validation("unknown feature flag: " + strings.Join(unknown, ", "))
}

func requireTenant(ctx context.Context) (string, error) {
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		return "", apperr.BadRequest("choose a tenant before changing its feature flags")
	}
	return tenantID, nil
}

// SetFlags writes flags into every company of the tenant in ctx, keeping the
// flags a company already has that the call does not name, then drops the
// cached reads so the change applies on the next request.
func (s *Service) SetFlags(ctx context.Context, flags map[string]bool) error {
	tenantID, err := requireTenant(ctx)
	if err != nil {
		return err
	}
	if err := ValidateCompanyFlags(flags); err != nil {
		return err
	}
	if len(flags) == 0 {
		return nil
	}
	defer InvalidateCompanyFlags(tenantID)
	return inFlagTx(ctx, func(ctx context.Context) error {
		companies, _, err := s.repo.List(ctx, "Company", map[string]any{"tenant_id": tenantID}, maxTenantCompanies, 0)
		if err != nil {
			return logFlagWriteFailure(ctx, "list_companies", fmt.Errorf("list companies: %w", err))
		}
		for _, company := range companies {
			companyID := conv.AsString(company["id"])
			if companyID == "" {
				continue
			}
			// Entity writes are scoped to the company in ctx (the caller may be a
			// platform operator scoped to the tenant only, or to another company).
			scope := tenant.FromContext(ctx)
			scope.CompanyID = companyID
			if err := s.setCompanyFlags(tenant.WithScope(ctx, scope), tenantID, companyID, flags); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) setCompanyFlags(ctx context.Context, tenantID, companyID string, flags map[string]bool) error {
	rows, _, err := s.repo.ListForUpdate(ctx, "CompanySettings", map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"key":        companyFlagsSettingKey,
	}, 1, 0)
	if err != nil {
		return logFlagWriteFailure(ctx, "list_settings", fmt.Errorf("read feature flags of company %s: %w", companyID, err))
	}
	if len(rows) > 0 {
		id := conv.AsString(rows[0]["id"])
		merged := mergeCompanyFlags(parseCompanyFlagMap(rows[0]["value"]), flags)
		if _, err := s.repo.Update(ctx, "CompanySettings", id, map[string]any{"value": merged}); err != nil {
			return logFlagWriteFailure(ctx, "update_settings", fmt.Errorf("save feature flags of company %s: %w", companyID, err))
		}
		return nil
	}
	if _, err := s.repo.Create(ctx, "CompanySettings", map[string]any{
		"id":         uuid.NewString(),
		"tenant_id":  tenantID,
		"company_id": companyID,
		"key":        companyFlagsSettingKey,
		"value":      mergeCompanyFlags(nil, flags),
	}); err != nil {
		return logFlagWriteFailure(ctx, "create_settings", fmt.Errorf("save feature flags of company %s: %w", companyID, err))
	}
	return nil
}

// OwnerSwitchableFlags are the flags a company's own administrator may turn
// on or off for their company (Settings > Workflow "Business rules", Settings
// > POS "Till features"). The rest are platform-managed.
var OwnerSwitchableFlags = map[string]bool{
	"logic_engine_pricing": true,
	"advanced_promotions":  true,
	"pos_loyalty_program":  true,
	// Till features (Settings > POS).
	"pos_gift_cards":       true,
	"pos_returns":          true,
	"pos_discounts":        true,
	"pos_customer_display": true,
	"pos_hospitality_mode": true,
	"pos_salesperson":      true,
}

// SetCompanyFlags writes owner-switchable flags into the feature_flags row of
// the company in ctx only, keeping its other flags, then drops the cached reads.
func (s *Service) SetCompanyFlags(ctx context.Context, flags map[string]bool) error {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return apperr.BadRequest("choose a company before changing its business rules")
	}
	for name := range flags {
		if !OwnerSwitchableFlags[name] {
			return apperr.Validation("this switch is not one a company can change: " + name)
		}
	}
	if len(flags) == 0 {
		return nil
	}
	defer InvalidateCompanyFlags(scope.TenantID)
	return inFlagTx(ctx, func(ctx context.Context) error {
		return s.setCompanyFlags(ctx, scope.TenantID, scope.CompanyID, flags)
	})
}

// SwitchOnOwnRule makes a rule count that the company of ctx publishes of its
// own when the rule's switch is off by default. A switch somebody set stays as
// it is.
func (s *Service) SwitchOnOwnRule(ctx context.Context, logicKey string) error {
	scope := tenant.FromContext(ctx)
	flag := LogicKeyFeatureFlag(logicKey)
	if flag == "" || DefaultCompanyFlags[flag] || scope.TenantID == "" || scope.CompanyID == "" {
		return nil
	}
	defer InvalidateCompanyFlags(scope.TenantID)
	return inFlagTx(ctx, func(ctx context.Context) error {
		rows, _, err := s.repo.ListForUpdate(ctx, "CompanySettings", map[string]any{
			"tenant_id":  scope.TenantID,
			"company_id": scope.CompanyID,
			"key":        companyFlagsSettingKey,
		}, 1, 0)
		if err != nil {
			return logFlagWriteFailure(ctx, "list_settings", fmt.Errorf("read feature flags of company %s: %w", scope.CompanyID, err))
		}
		if len(rows) > 0 {
			if _, set := parseCompanyFlagMap(rows[0]["value"])[flag]; set {
				return nil
			}
		}
		return s.setCompanyFlags(ctx, scope.TenantID, scope.CompanyID, map[string]bool{flag: true})
	})
}

// ListFlags returns the tenant's live flags: every known flag at its default,
// overlaid with the values stored for the tenant's companies.
func (s *Service) ListFlags(ctx context.Context) (map[string]bool, error) {
	tenantID, err := requireTenant(ctx)
	if err != nil {
		return nil, err
	}
	rows, _, err := s.repo.List(ctx, "CompanySettings", map[string]any{
		"tenant_id": tenantID,
		"key":       companyFlagsSettingKey,
	}, maxTenantCompanies, 0)
	if err != nil {
		err = fmt.Errorf("list feature flags: %w", err)
		logging.LogInfraFailure(ctx, "features.flag.list_failed", "features.Service.ListFlags", "list", err)
		return nil, err
	}
	out := mergeCompanyFlags(nil, DefaultCompanyFlags)
	for _, row := range rows {
		for name, enabled := range parseCompanyFlagMap(row["value"]) {
			if _, known := DefaultCompanyFlags[name]; known {
				out[name] = enabled
			}
		}
	}
	return out, nil
}

func logFlagWriteFailure(ctx context.Context, step string, err error) error {
	logging.LogInfraFailure(ctx, "features.flag.write_failed", "features.Service.SetFlags", step, err)
	return err
}
