package logic

import (
	"context"
	"testing"

	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// BenchmarkPricingResolveTableOnly measures zen-go JDM evaluation for pricing.resolve
// (table-only hot path). Target: ~1000 evals/sec on typical dev hardware.
func BenchmarkPricingResolveTableOnly(b *testing.B) {
	jdm, ok := logicdefaults.PlatformDefaultTableJDM("pricing.resolve")
	if !ok || len(jdm) == 0 {
		b.Fatal("missing platform pricing.resolve JDM")
	}
	input := EnrichLogicTableInput("pricing.resolve", map[string]any{
		"product_id":        "p-bench",
		"quantity":          10.0,
		"customer_id":       "",
		"customer_group_id": "",
		"base_price":        100.0,
	})
	z := plogic.NewZen()
	s := &Service{}
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		zenOut, err := z.Evaluate(jdm, input)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := s.MapLogicOutput(ctx, "pricing.resolve", input, zenOut); err != nil {
			b.Fatal(err)
		}
	}
}
