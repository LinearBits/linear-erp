package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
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
