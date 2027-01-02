package service

import (
	"context"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type PosTerminalConfigRequest struct {
	RegisterID string `json:"register_id"`
}

type PosTerminalConfigResponse struct {
	Config map[string]any `json:"config"`
	// CompanySettings are the Settings → POS values the till applies itself
	// (the server enforces them too): the manual discount cap of each till
	// tier the company set, the payment methods the company takes, the
	// service charge and the kitchen printers. credit_rule is true when a
	// credit rule of the company's own decides who may buy on account, and
	// sale_rule when one may refuse a sale: the till then asks before a card is
	// charged.
	CompanySettings map[string]any `json:"company_settings"`
}

// tillCompanySettings is the till's copy of the company's POS settings.
// max_discount_pct names only the tiers the company set; the till keeps the
// role's built-in cap for the others.
func tillCompanySettings(rules posSettings) map[string]any {
	caps := map[string]any{}
	for tier, p := range map[string]possettings.Percent{
		possettings.TierCashier:    rules.MaxDiscountCashier,
		possettings.TierSupervisor: rules.MaxDiscountSupervisor,
		possettings.TierManager:    rules.MaxDiscountManager,
	} {
		if p.Set {
			caps[tier] = p.Value
		}
	}
	return map[string]any{
		"max_discount_pct": caps,
		// Settings → POS payment methods. Checkout refuses cash, card and the
		// credits when they are off; a wallet, bank transfer or cheque that is
		// off has no button, but an API caller may still send one.
		"accepted_tenders": map[string]any{
			"cash": rules.AcceptCash, "card": rules.AcceptCard,
			"store_credit": rules.AcceptStoreCredit, "account_credit": rules.AcceptAccountCredit,
			"mobile_payment": rules.OfferMobilePayment, "bank_transfer": rules.OfferBankTransfer,
			"check": rules.OfferCheck,
		},
		// The charge the till adds to an order of these types; checkout works
		// out the same one (serviceChargeFor) and refuses another.
		"service_charge": map[string]any{
			"pct": rules.ServiceCharge.Pct, "taxed": rules.ServiceCharge.Taxed,
			"order_types": rules.ServiceCharge.OrderTypes(),
		},
		// Where each kitchen station's tickets print, for the stations that do.
		"kitchen_printers":     rules.KitchenPrinters.ByStation(),
		"kitchen_paper_narrow": rules.KitchenPaperNarrow,
	}
}

func (s *DefaultService) GetPosTerminalConfig(ctx context.Context, req PosTerminalConfigRequest) (*PosTerminalConfigResponse, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	registerID := strings.TrimSpace(req.RegisterID)
	if registerID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("register_id and company scope are required")
	}
	register, err := s.deps.CRUD.Get(ctx, "Register", registerID)
	if err != nil {
		return nil, err
	}
	if crud.Stringify(register["company_id"]) != scope.CompanyID || crud.Stringify(register["tenant_id"]) != scope.TenantID {
		return nil, apperr.NotFound("register", registerID)
	}
	rows, _, err := s.deps.CRUD.List(ctx, "POSTerminalConfig", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"register_id": registerID, "is_active": true, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	rules, err := s.posSettingsFor(ctx, scope.CompanyID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "terminal_config.pos_settings", err)
	}
	out := &PosTerminalConfigResponse{CompanySettings: tillCompanySettings(rules)}
	// Checkout asks that rule itself, so a till that cannot tell goes on
	// selling by the credit limit.
	if own, err := runner.Own(ctx, "sales.credit_check"); err == nil {
		out.CompanySettings["credit_rule"] = own
	}
	out.CompanySettings["sale_rule"] = ownSaleRule(ctx)
	if len(rows) == 0 {
		return out, nil
	}
	out.Config = make(map[string]any)
	for _, key := range []string{
		"id", "register_id", "config_name", "is_active", "display_settings", "cart_settings",
		"payment_settings", "barcode_settings", "notification_settings",
		"keyboard_shortcuts", "quick_actions", "favorite_products", "favorite_categories",
		"idle_timeout_minutes", "security_settings", "customer_account_settings",
	} {
		if value, ok := rows[0][key]; ok {
			out.Config[key] = value
		}
	}
	return out, nil
}

// ownSaleRule reports whether the company has a rule on a checkout or on a new
// sale.
func ownSaleRule(ctx context.Context) bool {
	if own, err := runner.Own(ctx, "pos.checkout.validate"); err == nil && own {
		return true
	}
	live, err := crud.DefaultRegistry().Rules().Has(ctx, rulehooks.Record("Sale", rulehooks.Create))
	return err == nil && live
}

// SavePosTerminalConfigRequest persists per-register cockpit preferences on
// the register's active POSTerminalConfig row (creating one if absent).
type SavePosTerminalConfigRequest struct {
	RegisterID         string         `json:"register_id"`
	FavoriteProducts   *[]string      `json:"favorite_products,omitempty"`
	FavoriteCategories *[]string      `json:"favorite_categories,omitempty"`
	DisplaySettings    map[string]any `json:"display_settings,omitempty"`
	CartSettings       map[string]any `json:"cart_settings,omitempty"`
	PaymentSettings    map[string]any `json:"payment_settings,omitempty"`
	KeyboardShortcuts  map[string]any `json:"keyboard_shortcuts,omitempty"`
}

const (
	maxFavoriteProducts   = 60
	maxFavoriteCategories = 40
)

func cleanUniqueIDs(raw []string, limit int) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, min(len(raw), limit))
	for _, entry := range raw {
		id := strings.TrimSpace(entry)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func mergeJSONMap(existing any, patch map[string]any) map[string]any {
	out := map[string]any{}
	if prev, ok := existing.(map[string]any); ok {
		for k, v := range prev {
			out[k] = v
		}
	}
	for k, v := range patch {
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}

// SavePosTerminalConfig upserts per-register POS preferences (pinned favorites,
// display/density/sound settings, and drawer safe-drop cash threshold) on the
// register's active POSTerminalConfig row.
func (s *DefaultService) SavePosTerminalConfig(
	ctx context.Context,
	req SavePosTerminalConfigRequest,
) (*PosTerminalConfigResponse, error) {
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	registerID := strings.TrimSpace(req.RegisterID)
	if registerID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("register_id and company scope are required")
	}
	register, err := s.deps.CRUD.Get(ctx, "Register", registerID)
	if err != nil {
		return nil, err
	}
	if crud.Stringify(register["company_id"]) != scope.CompanyID || crud.Stringify(register["tenant_id"]) != scope.TenantID {
		return nil, apperr.NotFound("register", registerID)
	}

	if req.PaymentSettings != nil {
		if err := s.authorizePaymentSettingsEdit(ctx, scope); err != nil {
			return nil, err
		}
		if rawLimit, ok := req.PaymentSettings["safe_drop_threshold"]; ok && rawLimit != nil {
			limit, ok := conv.AsFloat64(rawLimit)
			if !ok || math.IsNaN(limit) || math.IsInf(limit, 0) || limit < 0 {
				return nil, apperr.Validation("safe_drop_threshold must be a non-negative number")
			}
			req.PaymentSettings["safe_drop_threshold"] = limit
		}
	}

	rows, _, err := s.deps.CRUD.List(ctx, postTerminalConfigEntity, map[string]any{
		"tenant_id":    scope.TenantID,
		"company_id":   scope.CompanyID,
		"register_id":  registerID,
		"is_active":    true,
		"__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, err
	}

	var existing map[string]any
	if len(rows) > 0 {
		existing = rows[0]
	}

	patch := map[string]any{}
	if req.FavoriteProducts != nil {
		patch["favorite_products"] = cleanUniqueIDs(*req.FavoriteProducts, maxFavoriteProducts)
	}
	if req.FavoriteCategories != nil {
		patch["favorite_categories"] = cleanUniqueIDs(*req.FavoriteCategories, maxFavoriteCategories)
	}
	if req.DisplaySettings != nil {
		patch["display_settings"] = mergeJSONMap(existing["display_settings"], req.DisplaySettings)
	}
	if req.CartSettings != nil {
		patch["cart_settings"] = mergeJSONMap(existing["cart_settings"], req.CartSettings)
	}
	if req.PaymentSettings != nil {
		patch["payment_settings"] = mergeJSONMap(existing["payment_settings"], req.PaymentSettings)
	}
	if req.KeyboardShortcuts != nil {
		patch["keyboard_shortcuts"] = mergeJSONMap(existing["keyboard_shortcuts"], req.KeyboardShortcuts)
	}

	if existing != nil {
		if len(patch) > 0 {
			id := strings.TrimSpace(crud.Stringify(existing["id"]))
			if _, err := s.deps.CRUD.Update(ctx, postTerminalConfigEntity, id, patch); err != nil {
				return nil, err
			}
		}
	} else {
		regName := strings.TrimSpace(crud.Stringify(register["name"]))
		if regName == "" {
			regName = "Register"
		}
		record := map[string]any{
			"id":                    uuid.New().String(),
			"tenant_id":             scope.TenantID,
			"company_id":            scope.CompanyID,
			"register_id":           registerID,
			"last_used_register_id": registerID,
			"config_name":           regName + " profile",
			"is_active":             true,
		}
		for k, v := range patch {
			record[k] = v
		}
		if _, err := s.deps.CRUD.Create(ctx, postTerminalConfigEntity, record); err != nil {
			return nil, err
		}
	}

	return s.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{RegisterID: registerID})
}

func (s *DefaultService) authorizePaymentSettingsEdit(ctx context.Context, scope tenant.ResolvedScope) error {
	role := tenant.PolicyRole(tenant.EffectiveRole(ctx, "cashier"))
	if tenant.IsTenantAdminRole(role) || strings.EqualFold(strings.TrimSpace(role), "setup_admin") {
		return nil
	}
	if s.authz == nil {
		return apperr.Forbidden("only a manager or administrator can change drawer cash thresholds")
	}
	for _, check := range []struct {
		resource, action string
	}{
		{"pos", "configure"},
		{"pos", "admin"},
		{"pos", "approve"},
		{"register", plugincaps.ActionEdit},
	} {
		decision := s.authz.Authorize(ctx, plugincaps.AuthorizeRequest{
			UserID:    scope.UserID,
			TenantID:  scope.TenantID,
			CompanyID: scope.CompanyID,
			Resource:  check.resource,
			Action:    check.action,
		})
		if decision.Allowed {
			return nil
		}
	}
	return apperr.Forbidden("only a manager or administrator can change drawer cash thresholds")
}
