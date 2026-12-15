package features

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The reader takes the company's own "feature_flags" row and nothing else:
// another company's row, or another settings row of the same company whose
// value happens to hold booleans, is not a flag.
func TestCompanyFlags_IsEnabled_ReadsOnlyTheCompanyFlagsRow(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CompanySettings",
		map[string]any{
			"id":         "other-company-flags",
			"tenant_id":  "t1",
			"company_id": "c2",
			"key":        "feature_flags",
			"value":      map[string]any{"pos_returns": false},
		},
		map[string]any{
			"id":         "company-pos-settings",
			"tenant_id":  "t1",
			"company_id": "c1",
			"key":        "pos",
			"value":      map[string]any{"pos_gift_cards": false},
		},
		map[string]any{
			"id":         "company-flags",
			"tenant_id":  "t1",
			"company_id": "c1",
			"key":        "feature_flags",
			"value":      map[string]any{"logic_engine_pricing": false},
		},
	)

	reader := NewCompanyFlags(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if reader.IsEnabled(ctx, "logic_engine_pricing") {
		t.Fatal("the company's flag row turns logic_engine_pricing off")
	}
	if !reader.IsEnabled(ctx, "pos_returns") {
		t.Fatal("another company's flag leaked into c1")
	}
	if !reader.IsEnabled(ctx, "pos_gift_cards") {
		t.Fatal("a non-flag settings row was read as flags")
	}
	if reader.IsEnabled(ctx, "not_a_flag") {
		t.Fatal("an unknown flag reads as off")
	}
}

func TestLogicKeyEnabled_RespectsRegisteredReader(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CompanySettings", map[string]any{
		"id":         "company-flags",
		"tenant_id":  "t1",
		"company_id": "c1",
		"key":        "feature_flags",
		"value":      map[string]any{"advanced_promotions": false},
	})

	RegisterCompanyFlags(NewCompanyFlags(repo))
	t.Cleanup(func() { RegisterCompanyFlags(nil) })

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if LogicKeyEnabled(ctx, "promotions.apply") {
		t.Fatal("expected promotions.apply to be gated off")
	}
	if !LogicKeyEnabled(ctx, "pos.checkout.validate") {
		t.Fatal("expected unmapped logic keys to remain enabled")
	}
}

func TestLogicKeyEnabled_AllowsWhenReaderNotRegistered(t *testing.T) {
	RegisterCompanyFlags(nil)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if !LogicKeyEnabled(ctx, "pricing.resolve") {
		t.Fatal("expected test fallback when reader is not wired")
	}
	_ = runner.Available()
}
