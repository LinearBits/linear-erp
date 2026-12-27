package approvalchain

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestEveryRecordTypeHasItsRecord(t *testing.T) {
	for _, recordType := range RecordTypes {
		if EntityOf(recordType) == "" {
			t.Errorf("nobody can tell what kind of record %s is", recordType)
		}
	}
	if len(recordEntities) != len(RecordTypes) {
		t.Errorf("%d kinds have a record and %d can be approved", len(recordEntities), len(RecordTypes))
	}
	if got := EntityOf(" Supplier_Bill "); got != "Invoice" {
		t.Errorf("a supplier bill is a %q", got)
	}
	if got := EntityOf("spaceship"); got != "" {
		t.Errorf("a spaceship is a %q", got)
	}
}

// recordRule keeps which record it was asked about.
type recordRule struct {
	ruleFake
	records []string
}

func (r *recordRule) Route(ctx context.Context, _ plugincaps.CRUDPort, _ string, _ float64) (*Chain, error) {
	r.records = append(r.records, RecordID(ctx))
	return nil, nil
}

// The company's rule is told which record it routes where that is known: what
// it decides is found in the history of the record.
func TestTheApprovalRuleIsToldTheRecord(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	rule := &recordRule{ruleFake: ruleFake{names: []string{RecordSupplierBill}}}
	useRule(t, rule)
	if _, err := Route(ctx, chainRows{}, RecordSupplierBill, "inv-1", "INV-1", 10, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := MatchAmount(ForRecord(ctx, " inv-2 "), chainRows{}, RecordSupplierBill, func() (float64, error) { return 10, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := Match(ctx, chainRows{}, RecordSupplierBill, 10); err != nil {
		t.Fatal(err)
	}
	if len(rule.records) != 3 || rule.records[0] != "inv-1" || rule.records[1] != "inv-2" || rule.records[2] != "" {
		t.Errorf("the rule was asked about %q, want the two bills and once about none", rule.records)
	}
}
