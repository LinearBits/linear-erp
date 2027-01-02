package service

import (
	"math"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Replenishment planning defaults.
const (
	// DefaultServiceLevel is the share of replenishment cycles (in percent)
	// that should end without running out.
	DefaultServiceLevel = 95.0
	// DefaultReviewDays is how often the plan is acted on.
	DefaultReviewDays = 7
	// DefaultCycleDays is how many days of demand one order should cover
	// beyond the time it takes to arrive.
	DefaultCycleDays = 30
	// MaxLeadTimeDays bounds the lead time a plan works with: two years. A
	// longer one on a product is a typing slip, and the plan walks every day
	// of it.
	MaxLeadTimeDays = 730
)

// Urgency of a product in the plan.
const (
	// UrgencyOverdue: stock dips into its buffer before an order placed today
	// could arrive.
	UrgencyOverdue = "overdue"
	// UrgencyOrderNow: waiting for the next review would be too late.
	UrgencyOrderNow = "order_now"
	// UrgencySoon: the review after the next one will have to order.
	UrgencySoon = "soon"
	// UrgencyCovered: stock and open orders cover the plan.
	UrgencyCovered = "covered"
)

// Receipt is stock still to come on an open purchase order.
type Receipt struct {
	Quantity float64
	// Due is the day it is expected; zero when the order has no date.
	Due time.Time
}

// PlanPeriod is one forecast period: its first and last day and the demand
// predicted for it.
type PlanPeriod struct {
	Start, End time.Time
	Demand     float64
}

// PlanInput is what is known about one product on the planning day. Days are
// midnight UTC of the company's calendar date.
type PlanInput struct {
	Today time.Time
	// OnHand is the stock in the warehouses the forecast covers; Reserved the
	// part of it already promised.
	OnHand, Reserved float64
	Receipts         []Receipt
	// Periods are the forecast, in order. A day outside them takes the rate
	// of the nearest period.
	Periods []PlanPeriod
	// Sigma is the spread of one period's forecast error.
	Sigma        float64
	LeadTimeDays int
	ReviewDays   int
	CycleDays    int
	// ServiceLevel is the percentage of cycles that should not run out.
	ServiceLevel float64
	// MinOrder is the smallest quantity worth ordering; MaxStock the most to
	// hold (0: no limit either way).
	MinOrder, MaxStock float64
}

// ProjectedPeriod is the stock one forecast period opens and closes with. A
// negative closing balance is demand the plan cannot serve.
type ProjectedPeriod struct {
	Start    time.Time
	End      time.Time
	Opening  float64
	Demand   float64
	Receipts float64
	Closing  float64
}

// PlanResult is what to do about one product.
type PlanResult struct {
	// DailyDemand is the mean forecast demand per day until an order placed
	// at the next review would arrive.
	DailyDemand float64
	// SafetyStock is the buffer against the forecast being wrong over that
	// time, at the service level.
	SafetyStock float64
	// ReorderPoint is the stock position at which to order: the demand until
	// an order placed at the next review arrives, plus the buffer.
	ReorderPoint float64
	// OrderUpTo is the position an order should restore: the reorder point
	// plus one cycle of demand.
	OrderUpTo float64
	// Available is OnHand less Reserved; OnOrder the open receipts; Position
	// their sum.
	Available, OnOrder, Position float64
	// SuggestedQuantity is what to order now: whole units, 0 when nothing is
	// needed or open orders already cover it.
	SuggestedQuantity float64
	// Expedite: stock dips into the buffer before an open order arrives, and
	// either enough is on order or a new order could not come sooner. Hurrying
	// the open order along is what helps.
	Expedite bool
	// Capped: the product's stock ceiling is below what the forecast needs, so
	// less is suggested than would keep the buffer.
	Capped bool
	// OverdueOnOrder is the quantity on orders past their expected day (the
	// projection takes it today) and UndatedOnOrder the quantity on orders
	// with no expected day (taken after the lead time). Both are counted on
	// trust.
	OverdueOnOrder, UndatedOnOrder float64
	// BufferBreach is the first day stock is projected below the buffer and
	// Stockout the first day it runs out; nil when neither happens within the
	// planning window.
	BufferBreach, Stockout *time.Time
	// OrderBy is the last day an order still arrives before the breach.
	OrderBy *time.Time
	// CoverDays is how many days the stock and open orders last; nil when
	// they outlast the planning window.
	CoverDays  *int
	Urgency    string
	Projection []ProjectedPeriod
	// HeldBack: the company's own reorder rule says not to order the product.
	HeldBack bool
	// RuleLevel is that rule's level when stock is at or below it (0
	// otherwise), and Priority how pressing the rule calls it.
	RuleLevel float64
	Priority  string
}

// serviceFactor is the number of standard deviations of buffer that keeps
// the share level (in percent) of cycles from running out (one-sided normal
// quantile): 1.645 at 95%.
func serviceFactor(level float64) float64 {
	if level <= 50 {
		return 0
	}
	level = math.Min(level, 99.99)
	return math.Sqrt2 * math.Erfinv(2*level/100-1)
}

func days(d time.Duration) int { return int(math.Round(d.Hours() / 24)) }

// demandRate returns the forecast demand per day on day: its period's demand
// spread evenly over the period's days.
func demandRate(periods []PlanPeriod, day time.Time) float64 {
	if len(periods) == 0 {
		return 0
	}
	p := periods[len(periods)-1]
	for _, candidate := range periods {
		if !day.After(candidate.End) {
			p = candidate
			break
		}
	}
	length := days(p.End.Sub(p.Start)) + 1
	if length <= 0 {
		return 0
	}
	return math.Max(0, p.Demand) / float64(length)
}

// meanPeriodDays is the average length of the forecast periods in days.
func meanPeriodDays(periods []PlanPeriod) float64 {
	if len(periods) == 0 {
		return 1
	}
	total := 0
	for _, p := range periods {
		total += days(p.End.Sub(p.Start)) + 1
	}
	return math.Max(1, float64(total)/float64(len(periods)))
}

// Plan projects a product's stock day by day against its forecast and says
// whether, when and how much to order.
//
// Stock is protected over the lead time plus the review interval: an order
// decided at the next review arrives that long from today, so the reorder
// point is the demand forecast for those days plus a buffer of
// serviceFactor · sigma · √(days / period length). The projection takes each
// open receipt on its due day (today if overdue, after the lead time if the
// order has no date) and the forecast demand of each day. When it dips under
// the buffer inside the protected time, the plan orders up to the reorder
// point plus one cycle of demand, at least MinOrder and never past MaxStock.
// An open order due after the dip is to be expedited when it would cover the
// need, or when an order placed today could not arrive before the dip either.
//
// A product with no forecast demand is covered: there is nothing to plan
// against.
func Plan(in PlanInput) PlanResult {
	lead := min(max(in.LeadTimeDays, 0), MaxLeadTimeDays)
	review := max(in.ReviewDays, 1)
	cycle := max(in.CycleDays, 1)
	protect := lead + review
	window := protect + cycle
	if n := len(in.Periods); n > 0 {
		window = max(window, days(in.Periods[n-1].End.Sub(in.Today))+1)
	}

	demandOver := func(nDays int) float64 {
		var sum float64
		for d := 0; d < nDays; d++ {
			sum += demandRate(in.Periods, in.Today.AddDate(0, 0, d))
		}
		return sum
	}
	protectDemand := demandOver(protect)

	out := PlanResult{
		Available: round4(in.OnHand - in.Reserved),
		Urgency:   UrgencyCovered,
	}
	receiptsOn := make(map[int]float64)
	for _, r := range in.Receipts {
		if r.Quantity <= 0 {
			continue
		}
		due := lead
		switch {
		case r.Due.IsZero():
			out.UndatedOnOrder += r.Quantity
		case r.Due.Before(in.Today):
			due = 0
			out.OverdueOnOrder += r.Quantity
		default:
			due = days(r.Due.Sub(in.Today))
		}
		receiptsOn[due] += r.Quantity
		out.OnOrder += r.Quantity
	}
	out.OnOrder = round4(out.OnOrder)
	out.OverdueOnOrder, out.UndatedOnOrder = round4(out.OverdueOnOrder), round4(out.UndatedOnOrder)
	out.Position = round4(out.Available + out.OnOrder)
	out.DailyDemand = round4(protectDemand / float64(protect))
	out.SafetyStock = round4(serviceFactor(in.ServiceLevel) * math.Max(0, in.Sigma) *
		math.Sqrt(float64(protect)/meanPeriodDays(in.Periods)))
	out.ReorderPoint = round4(protectDemand + out.SafetyStock)
	wanted := round4(demandOver(protect+cycle) + out.SafetyStock)
	out.OrderUpTo = wanted
	if in.MaxStock > 0 {
		out.OrderUpTo = math.Min(out.OrderUpTo, in.MaxStock)
	}

	// Day-by-day projection: receipts arrive before the day's demand.
	balance := in.OnHand - in.Reserved
	period := 0
	breachDay := -1
	var open *ProjectedPeriod
	closePeriod := func() {
		if open != nil {
			open.Demand, open.Receipts, open.Closing = round4(open.Demand), round4(open.Receipts), round4(balance)
			out.Projection = append(out.Projection, *open)
			open = nil
		}
	}
	for d := 0; d < window; d++ {
		day := in.Today.AddDate(0, 0, d)
		for period < len(in.Periods) && day.After(in.Periods[period].End) {
			closePeriod()
			period++
		}
		if open == nil && period < len(in.Periods) && !day.Before(in.Periods[period].Start) {
			open = &ProjectedPeriod{Start: in.Periods[period].Start, End: in.Periods[period].End, Opening: round4(balance)}
		}
		received := receiptsOn[d]
		demand := demandRate(in.Periods, day)
		balance += received - demand
		if open != nil {
			open.Receipts += received
			open.Demand += demand
		}
		if out.BufferBreach == nil && balance < out.SafetyStock-1e-9 {
			breach := day
			out.BufferBreach = &breach
			breachDay = d
		}
		if out.Stockout == nil && balance < -1e-9 {
			stockout := day
			out.Stockout = &stockout
			cover := d
			out.CoverDays = &cover
		}
	}
	closePeriod()

	if demandOver(window) <= 0 || out.BufferBreach == nil {
		return out
	}
	orderBy := out.BufferBreach.AddDate(0, 0, -lead)
	out.OrderBy = &orderBy
	slack := days(orderBy.Sub(in.Today))
	switch {
	case slack < 0:
		out.Urgency = UrgencyOverdue
	case slack <= review:
		out.Urgency = UrgencyOrderNow
	case slack <= 2*review:
		out.Urgency = UrgencySoon
		return out
	default:
		return out
	}

	// An open order due after the dip would prevent it if it came sooner.
	late := false
	for due, quantity := range receiptsOn {
		if due > breachDay && quantity > 0 {
			late = true
			break
		}
	}
	out.Capped = in.MaxStock > 0 && wanted > in.MaxStock+1e-9 && wanted > out.Position+1e-9
	need := out.OrderUpTo - out.Position
	if need <= 0 {
		// Enough is on its way, but not in time; or the ceiling forbids more.
		out.Expedite = late
		return out
	}
	// A new order placed today arrives after the dip: the open one is the
	// only stock that can still be brought in before it.
	out.Expedite = late && slack < 0
	out.SuggestedQuantity = in.orderQuantity(need, out.Position)
	return out
}

// orderQuantity is what to order for a need above zero: whole units, at least
// the smallest quantity worth ordering and never past the maximum stock.
func (in PlanInput) orderQuantity(need, position float64) float64 {
	need = math.Max(need, in.MinOrder)
	if in.MaxStock > 0 {
		need = math.Min(need, math.Max(0, in.MaxStock-position))
	}
	if need <= 0 {
		return 0
	}
	return math.Ceil(need - 1e-9)
}

func (in PlanInput) hasLateReceipt(breach *time.Time) bool {
	if breach == nil {
		return false
	}
	lead := min(max(in.LeadTimeDays, 0), MaxLeadTimeDays)
	breachDay := days(breach.Sub(in.Today))
	for _, r := range in.Receipts {
		if r.Quantity <= 0 {
			continue
		}
		due := lead
		switch {
		case r.Due.IsZero():
		case r.Due.Before(in.Today):
			due = 0
		default:
			due = days(r.Due.Sub(in.Today))
		}
		if due > breachDay {
			return true
		}
	}
	return false
}

// follow puts the company's own reorder rule over the plan. An item the rule
// holds back is not ordered. One at or below the rule's level is ordered now: as
// many as the rule suggests, less what is on order, or else up to the plan's
// level or the rule's. Above that level the forecast decides.
func (p PlanResult) follow(rule plugincaps.ReorderAdvice, in PlanInput) PlanResult {
	if rule.HeldBack {
		p.HeldBack, p.Urgency, p.SuggestedQuantity = true, UrgencyCovered, 0
		p.Expedite, p.Capped, p.OrderBy = false, false, nil
		return p
	}
	if rule.Level <= 0 || in.OnHand > rule.Level {
		return p
	}
	p.RuleLevel, p.Priority = rule.Level, rule.Priority
	if rule.SuggestedQuantity > 0 {
		p.SuggestedQuantity = math.Max(0, math.Ceil(round4(rule.SuggestedQuantity-p.OnOrder)))
	} else if need := math.Max(p.OrderUpTo, rule.Level) - p.Position; need > 0 {
		p.SuggestedQuantity = in.orderQuantity(need, p.Position)
	}
	if p.SuggestedQuantity > 0 && (p.Urgency == UrgencySoon || p.Urgency == UrgencyCovered) {
		today := in.Today
		p.Urgency, p.OrderBy = UrgencyOrderNow, &today
	} else if p.SuggestedQuantity == 0 && (p.Urgency == UrgencyOrderNow || p.Urgency == UrgencyOverdue) {
		if in.hasLateReceipt(p.BufferBreach) {
			p.Expedite = true
		}
		if !p.Expedite && !p.Capped {
			p.Urgency = UrgencyCovered
			p.OrderBy = nil
		}
	}
	return p
}
