package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type setupTaxPort struct {
	plugincaps.TaxCalculationPort
	zone bool
}

func (p setupTaxPort) TaxRates(context.Context) (plugincaps.TaxRateTable, error) {
	return plugincaps.TaxRateTable{HasDefaultZone: p.zone}, nil
}

// The till learns a new shop's missing tax zone and its queued sale journals
// (with the ledger's latest refusal).
func TestGetShopSetupStatus(t *testing.T) {
	for name, tc := range map[string]struct {
		zone    bool
		finance bool
		want    map[string]any
	}{
		"set up, no accounting": {zone: true, want: map[string]any{"tax_zone_configured": true, "pending_sale_journals": int64(0), "journal_error": ""}},
		"no zone, journals waiting for the ledger": {
			finance: true,
			want:    map[string]any{"tax_zone_configured": false, "pending_sale_journals": int64(3), "journal_error": "period closed"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var requests *fakeJournalRequests
			if tc.finance {
				requests = &fakeJournalRequests{}
			}
			svc, _ := journalService(requests)
			svc.taxCalc = setupTaxPort{zone: tc.zone}
			out, err := svc.GetShopSetupStatus(journalCtx(), struct{}{})
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range tc.want {
				if out[k] != v {
					t.Errorf("%s = %v, want %v", k, out[k], v)
				}
			}
		})
	}
}
