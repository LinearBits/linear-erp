package approvalchain

import (
	"context"
	"slices"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RuleRouteID is the id of the route the company's approval rule makes, where a
// stored chain has its own.
const RuleRouteID = "rule:approval.route"

// Rule is the company's own approval rule (approval.route), as it is asked
// about records whose modules look for a chain only.
type Rule interface {
	// Names reports whether the company has an approval rule of its own that
	// names recordType. A rule speaks for such a record only then: the row at
	// its end that is meant for everything else was written when these records
	// did not ask it.
	Names(ctx context.Context, recordType string) (bool, error)
	// Route is who the rule sends a record to, as a chain of one stage, nil when
	// it asks nobody.
	Route(ctx context.Context, repo plugincaps.CRUDPort, recordType string, amount float64) (*Chain, error)
}

var companyRule atomic.Pointer[Rule]

// SetRule sets the approval rule. Until it is set, chains alone decide.
func SetRule(rule Rule) { companyRule.Store(&rule) }

// askedHere are the record types that are put to the rule when no chain covers
// them. The others ask it when they are submitted (route.SubmitEntityApproval).
var askedHere = []string{
	RecordLeaveRequest, RecordStockCount, RecordTimesheet, RecordJournalEntry, RecordBudget,
	RecordSupplierBill, RecordSupplierPayment, RecordCustomerRefund,
}

// AskedOnceNamed reports whether the approval rule is asked about recordType
// only when it names it.
func AskedOnceNamed(recordType string) bool { return slices.Contains(askedHere, recordType) }

// ruleFor is the company's approval rule when it speaks for recordType, else nil.
func ruleFor(ctx context.Context, recordType string) (Rule, error) {
	set := companyRule.Load()
	if set == nil || !AskedOnceNamed(recordType) {
		return nil, nil
	}
	names, err := (*set).Names(ctx, recordType)
	if err != nil || !names {
		return nil, err
	}
	return *set, nil
}
