package logicdefaults_test

import (
	"testing"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	"github.com/LinearBits/linear-erp/internal/platform/logic"
)

func TestApplyDefaultContent_PricingResolve(t *testing.T) {
	empty := []byte(`{"nodes":[],"edges":[]}`)
	out := logicdefaults.ApplyDefaultContent("pricing.resolve", empty)
	if len(out) <= len(empty) {
		t.Fatal("expected platform default JDM for pricing.resolve")
	}
	unchanged := logicdefaults.ApplyDefaultContent("pricing.resolve", out)
	if string(unchanged) != string(out) {
		t.Fatal("non-empty graph should be preserved")
	}
}

func TestApplyDefaultContent_AuthLoginRedirect(t *testing.T) {
	empty := []byte(`{"nodes":[],"edges":[]}`)
	out := logicdefaults.ApplyDefaultContent("promotions.stack_policy", empty)
	if len(out) <= len(empty) {
		t.Fatal("expected platform default JDM for promotions.stack_policy")
	}
}

func TestPlatformDefaultJDM_ValidatesWithZen(t *testing.T) {
	for _, key := range []string{
		"pricing.resolve",
		"promotions.stack_policy",
		"loyalty.calculate",
		"loyalty.validate_redemption",
		"sales.credit_check",
		"promotions.apply",
		"pos.checkout.validate",
		"pos.return.policy",
		"approval.route",
		"pos.session.open",
		"pos.session.close",
		"pos.overring.policy",
		"sales.discount_approval",
	} {
		jdm, ok := logicdefaults.PlatformDefaultTableJDM(key)
		if !ok {
			t.Fatalf("missing platform JDM for %q", key)
		}
		if err := logic.NewZen().ValidateJDM(jdm); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
}
