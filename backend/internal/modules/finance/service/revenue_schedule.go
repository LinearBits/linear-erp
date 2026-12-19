package service

import (
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Revenue recognition. A sales invoice books its revenue on its date
// (revenue_recognition empty or "immediate"), or spreads it over the service
// period it bills ("deferred", service_period_start .. service_period_end,
// inclusive): its journal credits the deferred revenue posting account
// instead of sales revenue, and its schedule (revenue_schedule_lines) splits
// the net amount, in the company currency, over the period's months. Each
// month is recognised on its last day by a journal that debits deferred
// revenue and credits the revenue account the invoice would otherwise have
// used. A subscription plan set to spread its revenue issues its renewals
// this way.
const (
	revenueRecognitionImmediate = "immediate"
	revenueRecognitionDeferred  = "deferred"

	// deferredRevenueSymbol is the posting account a deferred invoice
	// credits and its recognition journals debit.
	deferredRevenueSymbol = "deferred_revenue"

	// maxRevenueScheduleMonths bounds a deferred invoice's service period.
	maxRevenueScheduleMonths = 120
	// wholeMonthToleranceDays: a period ending within this many days of a
	// whole number of months counts as that many whole months, so a period
	// a month-end anchor clamped (Jan 31 .. Feb 27) is still one month.
	wholeMonthToleranceDays = 3

	revenueSourceInvoice    = "invoice"
	revenueSourceCreditNote = "credit_note"

	revenueLinePending    = "pending"
	revenueLineRecognized = "recognized"
	revenueLineCancelled  = "cancelled"
	revenueLineReversed   = "reversed"
)

// invoiceDefersRevenue reports a sales invoice that spreads its revenue.
func invoiceDefersRevenue(row map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(crud.Stringify(row["revenue_recognition"])), revenueRecognitionDeferred)
}

// invoiceServicePeriod is the service period an invoice bills; ok is false
// when it names none.
func invoiceServicePeriod(row map[string]any) (start, end time.Time, ok bool) {
	start, okStart := parseServiceDate(row["service_period_start"])
	end, okEnd := parseServiceDate(row["service_period_end"])
	if !okStart || !okEnd {
		return time.Time{}, time.Time{}, false
	}
	return start, end, true
}

func parseServiceDate(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, false
		}
		return revenueDay(t), true
	case *time.Time:
		if t == nil || t.IsZero() {
			return time.Time{}, false
		}
		return revenueDay(*t), true
	}
	raw := strings.TrimSpace(crud.Stringify(v))
	if raw == "" {
		return time.Time{}, false
	}
	if len(raw) >= len(time.DateOnly) {
		if d, err := time.Parse(time.DateOnly, raw[:len(time.DateOnly)]); err == nil {
			return d, true
		}
	}
	return time.Time{}, false
}

// revenueDay is the calendar date of t, as UTC midnight (how date columns
// are read and written).
func revenueDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// normalizeInvoiceRevenueRecognition checks an invoice's recognition fields
// as they will be saved (merged: the whole invoice). A deferred invoice is a
// sales invoice that names its service period.
func normalizeInvoiceRevenueRecognition(data, merged map[string]any) error {
	if raw, ok := data["revenue_recognition"]; ok {
		mode := strings.ToLower(strings.TrimSpace(crud.Stringify(raw)))
		switch mode {
		case "", revenueRecognitionImmediate:
			data["revenue_recognition"] = nil
			if mode != "" {
				data["revenue_recognition"] = revenueRecognitionImmediate
			}
		case revenueRecognitionDeferred:
			data["revenue_recognition"] = revenueRecognitionDeferred
		default:
			return apperr.Validation("revenue_recognition must be immediate or deferred")
		}
		merged["revenue_recognition"] = data["revenue_recognition"]
	}
	for _, field := range []string{"service_period_start", "service_period_end"} {
		raw, ok := data[field]
		if !ok {
			continue
		}
		if raw == nil || strings.TrimSpace(crud.Stringify(raw)) == "" {
			data[field] = nil
			merged[field] = nil
			continue
		}
		d, valid := parseServiceDate(raw)
		if !valid {
			return apperr.Validation(field + " must be a date (YYYY-MM-DD)")
		}
		data[field] = d.Format(time.DateOnly)
		merged[field] = data[field]
	}
	_, hasStart := parseServiceDate(merged["service_period_start"])
	_, hasEnd := parseServiceDate(merged["service_period_end"])
	if hasStart != hasEnd {
		return apperr.Validation("a service period needs both its first and its last day")
	}
	if start, end, ok := invoiceServicePeriod(merged); ok {
		if end.Before(start) {
			return apperr.Validation("the service period cannot end before it starts")
		}
		if months := len(revenueMonths(start, end)); months > maxRevenueScheduleMonths {
			return apperr.Validation(fmt.Sprintf("a service period can be at most %d months", maxRevenueScheduleMonths))
		}
	}
	if !invoiceDefersRevenue(merged) {
		return nil
	}
	if kind := strings.ToLower(strings.TrimSpace(crud.Stringify(merged["invoice_type"]))); kind != "" && kind != "sales" {
		return apperr.Validation("only a sales invoice can spread its revenue over a service period")
	}
	if !hasStart {
		return apperr.Validation("an invoice that spreads its revenue names the service period it bills")
	}
	return nil
}

// revenueMonth is one month of a service period, inclusive, and the share
// of a whole month it covers (1 for every month but a short last one).
type revenueMonth struct {
	Start, End time.Time
	Weight     float64
}

// addRevenueMonths is the day n months after start, on start's day of the
// month, or the last day of a month too short for it.
func addRevenueMonths(start time.Time, n int) time.Time {
	first := time.Date(start.Year(), start.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(start.Day(), last)-1)
}

// revenueMonths splits a service period into months from its first day. A
// period within wholeMonthToleranceDays of a whole number of months is that
// many equal months, the last ending on the period's last day; otherwise its
// last month is short and weighs the share of a whole month it covers.
func revenueMonths(start, end time.Time) []revenueMonth {
	start, end = revenueDay(start), revenueDay(end)
	if end.Before(start) {
		return nil
	}
	after := end.AddDate(0, 0, 1)
	n := 1
	for n <= maxRevenueScheduleMonths+1 && !addRevenueMonths(start, n).After(after) {
		n++
	}
	// addRevenueMonths(start, n-1) <= after < addRevenueMonths(start, n).
	whole := n - 1
	switch {
	case whole > 0 && after.Sub(addRevenueMonths(start, whole)) <= wholeMonthToleranceDays*24*time.Hour:
	case addRevenueMonths(start, n).Sub(after) <= wholeMonthToleranceDays*24*time.Hour:
		whole = n
	default:
		whole = -1
	}
	var out []revenueMonth
	if whole > 0 {
		for i := 0; i < whole; i++ {
			m := revenueMonth{Start: addRevenueMonths(start, i), End: addRevenueMonths(start, i+1).AddDate(0, 0, -1), Weight: 1}
			if i == whole-1 {
				m.End = end
			}
			out = append(out, m)
		}
		return out
	}
	for i := 0; ; i++ {
		from, next := addRevenueMonths(start, i), addRevenueMonths(start, i+1)
		if from.After(end) {
			break
		}
		m := revenueMonth{Start: from, End: next.AddDate(0, 0, -1), Weight: 1}
		if m.End.After(end) {
			full := next.Sub(from).Hours() / 24
			m.End = end
			m.Weight = (end.Sub(from).Hours()/24 + 1) / full
		}
		out = append(out, m)
		if len(out) > maxRevenueScheduleMonths+1 {
			break
		}
	}
	return out
}

// spreadMinor splits total minor units over weights using exact rational
// arithmetic: each part before the last is rounded half away from zero, and the
// last part takes the remainder so the parts always sum to total exactly.
func spreadMinor(total int64, weights []float64) []int64 {
	out := make([]int64, len(weights))
	if len(weights) == 0 || total == 0 {
		return out
	}
	ratWeights := make([]*big.Rat, len(weights))
	weightSum := new(big.Rat)
	for i, w := range weights {
		r := new(big.Rat)
		if w > 0 {
			r.SetFloat64(w)
		}
		ratWeights[i] = r
		weightSum.Add(weightSum, r)
	}
	if weightSum.Sign() <= 0 {
		return out
	}
	totalRat := new(big.Rat).SetInt64(total)
	var given int64
	for i := 0; i < len(weights)-1; i++ {
		exact := new(big.Rat).Mul(totalRat, ratWeights[i])
		exact.Quo(exact, weightSum)
		out[i] = roundRatHalfAwayFromZero(exact)
		given += out[i]
	}
	out[len(out)-1] = total - given
	return out
}

func roundRatHalfAwayFromZero(r *big.Rat) int64 {
	if r.Sign() == 0 {
		return 0
	}
	abs := new(big.Rat).Abs(r)
	quot := new(big.Int)
	rem := new(big.Int)
	quot.QuoRem(abs.Num(), abs.Denom(), rem)
	// Compare 2*rem >= denom for half-away-from-zero without floating-point drift.
	if new(big.Int).Lsh(rem, 1).Cmp(abs.Denom()) >= 0 {
		quot.Add(quot, big.NewInt(1))
	}
	if r.Sign() < 0 {
		quot.Neg(quot)
	}
	return quot.Int64()
}

// buildInvoiceRevenueSchedule spreads a deferred invoice's net amount over
// its service period's months, one pending line a month.
func buildInvoiceRevenueSchedule(
	tenantID, companyID, invoiceID string,
	start, end time.Time,
	amount float64, decimals int,
	revenueAccountID, deferredAccountID string,
) ([]types.RevenueScheduleLine, error) {
	months := revenueMonths(start, end)
	if len(months) == 0 {
		return nil, apperr.Validation("the invoice's service period has no days")
	}
	if len(months) > maxRevenueScheduleMonths {
		return nil, apperr.Validation(fmt.Sprintf("a service period can be at most %d months", maxRevenueScheduleMonths))
	}
	weights := make([]float64, len(months))
	for i, m := range months {
		weights[i] = m.Weight
	}
	parts := spreadMinor(money.ToMinor(amount, decimals), weights)
	lines := make([]types.RevenueScheduleLine, 0, len(months))
	for i, m := range months {
		if parts[i] == 0 {
			continue
		}
		lines = append(lines, types.RevenueScheduleLine{
			TenantID: tenantID, CompanyID: companyID, InvoiceID: invoiceID,
			SourceType: revenueSourceInvoice, SourceID: invoiceID, LineNo: i + 1,
			PeriodStart: m.Start, PeriodEnd: m.End, RecognitionDate: m.End,
			Amount:           money.FromMinor(parts[i], decimals),
			RevenueAccountID: revenueAccountID, DeferredAccountID: deferredAccountID,
			Status: revenueLinePending,
		})
	}
	return lines, nil
}

// revenuePendingMonth is what is still to be recognised in one month of a
// deferred invoice's schedule, net of the credit notes against it.
type revenuePendingMonth struct {
	PeriodStart, PeriodEnd, RecognitionDate time.Time
	RevenueAccountID, DeferredAccountID     string
	Minor                                   int64
}

// pendingRevenueMonths groups an invoice's pending lines by month, in
// recognition order.
func pendingRevenueMonths(lines []types.RevenueScheduleLine, decimals int) []revenuePendingMonth {
	var out []revenuePendingMonth
	index := map[string]int{}
	for _, l := range lines {
		if l.Status != revenueLinePending {
			continue
		}
		key := l.PeriodStart.Format(time.DateOnly) + "|" + l.RecognitionDate.Format(time.DateOnly)
		i, seen := index[key]
		if !seen {
			i = len(out)
			index[key] = i
			out = append(out, revenuePendingMonth{
				PeriodStart: l.PeriodStart, PeriodEnd: l.PeriodEnd, RecognitionDate: l.RecognitionDate,
				RevenueAccountID: l.RevenueAccountID, DeferredAccountID: l.DeferredAccountID,
			})
		}
		out[i].Minor += money.ToMinor(l.Amount, decimals)
	}
	slices.SortFunc(out, func(a, b revenuePendingMonth) int {
		return a.RecognitionDate.Compare(b.RecognitionDate)
	})
	return out
}

// creditNoteRevenueLines takes a credit note's share of what is still
// deferred off the months still to come: share (0..1] of each pending
// month, as negative lines, rounded per month with the last month taking the
// remainder. It returns the lines and the total taken off (positive).
func creditNoteRevenueLines(
	tenantID, companyID, invoiceID, creditNoteID string,
	pending []revenuePendingMonth,
	share float64, decimals int,
) ([]types.RevenueScheduleLine, float64) {
	if share <= 0 || len(pending) == 0 {
		return nil, 0
	}
	share = min(share, 1)
	var months []revenuePendingMonth
	var deferred int64
	for _, m := range pending {
		if m.Minor > 0 {
			months = append(months, m)
			deferred += m.Minor
		}
	}
	if deferred <= 0 {
		return nil, 0
	}
	taken := int64(math.Round(float64(deferred) * share))
	if taken <= 0 {
		return nil, 0
	}
	taken = min(taken, deferred)
	weights := make([]float64, len(months))
	for i, m := range months {
		weights[i] = float64(m.Minor)
	}
	parts := spreadMinor(taken, weights)
	// Cap each month at its remaining deferred balance and redistribute any
	// excess to months that still have capacity so no minor units vanish.
	var excess int64
	for i, m := range months {
		if parts[i] > m.Minor {
			excess += parts[i] - m.Minor
			parts[i] = m.Minor
		}
	}
	for i := len(months) - 1; i >= 0 && excess > 0; i-- {
		headroom := months[i].Minor - parts[i]
		if headroom <= 0 {
			continue
		}
		add := min(excess, headroom)
		parts[i] += add
		excess -= add
	}
	lines := make([]types.RevenueScheduleLine, 0, len(months))
	for i, m := range months {
		part := parts[i]
		if part <= 0 {
			continue
		}
		lines = append(lines, types.RevenueScheduleLine{
			TenantID: tenantID, CompanyID: companyID, InvoiceID: invoiceID,
			SourceType: revenueSourceCreditNote, SourceID: creditNoteID, LineNo: i + 1,
			PeriodStart: m.PeriodStart, PeriodEnd: m.PeriodEnd, RecognitionDate: m.RecognitionDate,
			Amount:           -money.FromMinor(part, decimals),
			RevenueAccountID: m.RevenueAccountID, DeferredAccountID: m.DeferredAccountID,
			Status: revenueLinePending,
		})
	}
	var total int64
	for _, l := range lines {
		total -= money.ToMinor(l.Amount, decimals)
	}
	return lines, money.FromMinor(total, decimals)
}
