// Package taxreturn names the journals that settle a filed tax return and the
// calendar periods returns cover, so finance (which files and pays returns)
// and reports (which computes them) read both the same way.
package taxreturn

import (
	"slices"
	"strings"
	"time"
)

// Journal reference types of a filed return: the entry that clears its tax
// off the tax accounts, and the payments made against it. Neither is tax of
// the period it is dated in.
const (
	SettlementReference = "tax_settlement"
	PaymentReference    = "tax_payment"
)

// IsSettlement reports a ledger source that settles or pays an earlier
// return, which a tax summary leaves out.
func IsSettlement(source string) bool {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case SettlementReference, PaymentReference:
		return true
	}
	return false
}

// Withholding is the type of return that declares tax deducted from supplier
// payments. The other types declare sales tax.
const Withholding = "withholding"

// SameTax reports two return types that declare the same tax, which a period
// is filed for once.
func SameTax(a, b string) bool { return (a == Withholding) == (b == Withholding) }

// OutputAccountKey and InputAccountKey name, in a filed return's raw_payload,
// the output- and input-tax accounts it was settled on. The company may map
// its tax to other accounts later; what the return declared stays on these.
const (
	OutputAccountKey = "output_tax_account_id"
	InputAccountKey  = "input_tax_account_id"
)

// Day is the calendar day a stored period bound names: the columns hold
// midnight UTC of the day.
func Day(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Period is a return's calendar period, both days included.
type Period struct{ Start, End time.Time }

// Overlaps reports a day both periods cover.
func (p Period) Overlaps(o Period) bool { return !p.Start.After(o.End) && !o.Start.After(p.End) }

// Merge joins periods that touch or overlap, so their ledger is read once.
func Merge(periods []Period) []Period {
	sorted := slices.Clone(periods)
	slices.SortFunc(sorted, func(a, b Period) int { return a.Start.Compare(b.Start) })
	var out []Period
	for _, p := range sorted {
		if n := len(out); n > 0 && !p.Start.After(out[n-1].End.AddDate(0, 0, 1)) {
			if p.End.After(out[n-1].End) {
				out[n-1].End = p.End
			}
			continue
		}
		out = append(out, p)
	}
	return out
}
