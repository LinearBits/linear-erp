package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGetPosTerminalConfigScopesAndProjectsOperationalSettings(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg", "tenant_id": "tenant", "company_id": "company"})
	repo.Seed("Register", map[string]any{"id": "foreign", "tenant_id": "tenant", "company_id": "other"})
	repo.Seed("POSTerminalConfig", map[string]any{
		"id": "config", "tenant_id": "tenant", "company_id": "company", "register_id": "reg",
		"is_active": true, "barcode_settings": map[string]any{"scan_delay_ms": 50}, "internal_secret": "excluded",
	})
	repo.Seed("POSTerminalConfig", map[string]any{
		"id": "foreign-config", "tenant_id": "tenant", "company_id": "other", "register_id": "reg", "is_active": true,
	})
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant", CompanyID: "company", UserID: "cashier", Role: "cashier"})
	out, err := svc.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{RegisterID: "reg"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Config["id"] != "config" || out.Config["barcode_settings"] == nil {
		t.Fatalf("unexpected config: %+v", out.Config)
	}
	for _, key := range []string{"internal_secret", "tenant_id", "company_id"} {
		if _, ok := out.Config[key]; ok {
			t.Fatalf("unexpected field %s", key)
		}
	}
	if _, err = svc.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{RegisterID: "foreign"}); !apperr.IsNotFound(err) {
		t.Fatalf("foreign register: %v", err)
	}
}

func TestGetPosTerminalConfigMissingAndInactiveConfig(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg", "tenant_id": "tenant", "company_id": "company"})
	repo.Seed("POSTerminalConfig", map[string]any{"id": "inactive", "tenant_id": "tenant", "company_id": "company", "register_id": "reg", "is_active": false})
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant", CompanyID: "company", UserID: "cashier"})
	out, err := svc.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{RegisterID: "reg"})
	if err != nil || out.Config != nil {
		t.Fatalf("inactive config: %+v, %v", out, err)
	}
	if _, err = svc.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{}); err == nil {
		t.Fatal("missing register was accepted")
	}
	ctx = tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant", UserID: "cashier"})
	if _, err = svc.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{RegisterID: "reg"}); err == nil {
		t.Fatal("missing company was accepted")
	}
}

// TestGetPosTerminalConfigCarriesCompanySettings: the till gets the discount
// caps the company set (only those), even for a register with no terminal
// settings of its own.
func TestGetPosTerminalConfigCarriesCompanySettings(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg", "tenant_id": "tenant", "company_id": "company"})
	for key, value := range map[string]any{
		possettings.KeyOpeningFloatApprovalAbove: "250", possettings.KeyMaxDiscountPctCashier: 15.0,
		possettings.KeyAcceptCard: "false", possettings.KeyOfferBankTransfer: "true",
	} {
		repo.Seed("SystemSetting", map[string]any{
			"id": key, "tenant_id": "tenant", "company_id": "company",
			"category": possettings.Category, "setting_key": key, "setting_value": value,
		})
	}
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant", CompanyID: "company", UserID: "cashier"})
	out, err := svc.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{RegisterID: "reg"})
	if err != nil {
		t.Fatal(err)
	}
	caps, _ := out.CompanySettings["max_discount_pct"].(map[string]any)
	if len(caps) != 1 || caps["cashier"] != 15.0 {
		t.Fatalf("max_discount_pct = %v, want only cashier 15", caps)
	}
	tenders, _ := out.CompanySettings["accepted_tenders"].(map[string]any)
	if tenders["card"] != false || tenders["cash"] != true {
		t.Fatalf("accepted_tenders = %v, want card off, cash on", tenders)
	}
	if tenders["bank_transfer"] != true || tenders["mobile_payment"] != false || tenders["check"] != false {
		t.Fatalf("accepted_tenders = %v, want only the bank transfer offered", tenders)
	}

	// The till is told whether a credit rule of the company's own decides who
	// may buy on account, and whether a rule of its own may refuse a sale.
	t.Cleanup(func() { runner.Register(nil) })
	for _, own := range []string{"", "sales.credit_check", "pos.checkout.validate"} {
		runner.Register(ruleOwner{key: own})
		out, err = svc.GetPosTerminalConfig(ctx, PosTerminalConfigRequest{RegisterID: "reg"})
		if err != nil || out.CompanySettings["credit_rule"] != (own == "sales.credit_check") ||
			out.CompanySettings["sale_rule"] != (own == "pos.checkout.validate") {
			t.Fatalf("with a rule on %q the till is told %v, %v", own, out.CompanySettings, err)
		}
	}
}

// ruleOwner is a company that wrote its own rule under key.
type ruleOwner struct {
	runner.Executor
	key string
}

func (c ruleOwner) Own(_ context.Context, key string) (bool, error) {
	return key == c.key, nil
}
