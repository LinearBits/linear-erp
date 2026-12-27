// Package membershiprule reads a company's own membership tier rule
// (memberships.tier_policy): the tier a customer's points and spending reach,
// the discount it gives, and whether and how a lapsed membership renews. The
// till's prices and the memberships app ask the same question here.
package membershiprule

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// Key is the rule's logic key.
const Key = "memberships.tier_policy"

// Input is what the rule decides from.
type Input struct {
	// CustomerID is whose spending is added up when the rule is the company's own.
	CustomerID    string
	PointsBalance float64
	// PointsEarned are all points the customer ever earned, spent ones too.
	PointsEarned  float64
	LifetimeSpend float64
	// Tier is the tier held now, by its code or name.
	Tier string
	// TierName is the name of that tier as the company wrote it.
	TierName string
	// DaysExpired is how long ago the membership ended; 0 while it runs.
	DaysExpired int
}

// SpendingReader is what a customer bought so far, less what they brought back.
type SpendingReader func(ctx context.Context, customerID string) (float64, error)

var spending atomic.Pointer[SpendingReader]

// RegisterSpending says who adds up what a customer spent. The customers module
// does when it starts; without it only the figure on the customer is known.
func RegisterSpending(read SpendingReader) { spending.Store(&read) }

// Result is what the company's own rule says. Own is false when nobody here
// published one: then the tier itself decides everything.
type Result struct {
	Own             bool
	QualifiedTier   string
	DiscountPercent float64
	HasDiscount     bool
	RenewalAllowed  bool
	GraceDays       int
}

// Covers reports whether a membership that ended daysExpired days ago is still
// in the days of grace the company's own rule gives it.
func (r Result) Covers(daysExpired int) bool {
	return r.Own && daysExpired > 0 && daysExpired <= r.GraceDays
}

// Own reports whether a rule the company or the workspace wrote decides now. A
// rule that cannot be read decides nothing.
func Own(ctx context.Context) bool {
	own, err := runner.Own(ctx, Key)
	if err != nil {
		logFailure(ctx, "read_rule", err)
	}
	return err == nil && own
}

// Evaluate runs the rule. The platform's default is an example with tiers and
// percentages nobody here chose, so it decides nothing.
func Evaluate(ctx context.Context, in Input) Result {
	none := Result{RenewalAllowed: true}
	spent, err := lifetimeSpend(ctx, in)
	if err != nil {
		// Asked with too little spending, the rule could take a tier away.
		logFailure(ctx, "read_spending", err)
		return none
	}
	r, ok := logicinvoke.ResolveOptional(runner.ForRecord(ctx, "Customer", in.CustomerID), Key, map[string]any{
		"points_balance":    max(in.PointsBalance, 0),
		"points_earned":     max(in.PointsEarned, 0),
		"lifetime_spend":    max(spent, 0),
		"current_tier":      strings.ToLower(strings.TrimSpace(in.Tier)),
		"current_tier_name": strings.TrimSpace(in.TierName),
		"days_expired":      float64(max(in.DaysExpired, 0)),
	})
	if !ok || r.Error != "" || !r.UsedLogic || !r.Source.Own() {
		return none
	}
	out := Result{Own: true, RenewalAllowed: true}
	if tier, found := logicinvoke.StringOutput(r.Output, "qualified_tier"); found {
		out.QualifiedTier = strings.TrimSpace(tier)
	}
	if pct, found := logicinvoke.FloatOutput(r.Output, "discount_pct"); found && pct >= 0 && pct <= 100 {
		out.DiscountPercent, out.HasDiscount = pct, true
	}
	if allow, found := logicinvoke.BoolOutput(r.Output, "renewal_allowed"); found {
		out.RenewalAllowed = allow
	}
	if grace, found := logicinvoke.FloatOutput(r.Output, "grace_days"); found && grace >= 0 {
		out.GraceDays = int(grace)
	}
	return out
}

// lifetimeSpend adds up what the customer spent, but only for a rule that will
// decide something: the platform's example decides nothing.
func lifetimeSpend(ctx context.Context, in Input) (float64, error) {
	read := spending.Load()
	if read == nil || *read == nil || in.CustomerID == "" || !Own(ctx) {
		return in.LifetimeSpend, nil
	}
	spent, err := (*read)(ctx, in.CustomerID)
	return max(in.LifetimeSpend, spent), err
}

func logFailure(ctx context.Context, step string, err error) {
	logging.InfraEvent(ctx, slog.LevelWarn, "memberships.tier_rule_failed",
		slog.String("step", step), logging.ErrorAttr(err))
}

// InputFor is the rule's input for a customer who holds tier.
func InputFor(customer, tier map[string]any, daysExpired int) Input {
	return Input{
		CustomerID:    strings.TrimSpace(conv.AsString(customer["id"])),
		PointsBalance: conv.ToFloat64(customer["loyalty_points"]),
		PointsEarned:  conv.ToFloat64(customer["total_points_earned"]),
		LifetimeSpend: conv.ToFloat64(customer["total_purchases"]),
		Tier:          TierName(tier),
		TierName:      strings.TrimSpace(conv.AsString(tier["name"])),
		DaysExpired:   daysExpired,
	}
}

// Reader loads one record by its id.
type Reader interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
}

// EvaluateMember asks the rule about a member whose membership ended
// daysExpired days ago; 0 while it runs.
func EvaluateMember(ctx context.Context, records Reader, member map[string]any, daysExpired int) (Result, error) {
	customer, err := related(ctx, records, "Customer", member["customer_id"])
	if err != nil {
		return Result{}, err
	}
	tier, err := related(ctx, records, "MembershipTier", member["membership_tier_id"])
	if err != nil {
		return Result{}, err
	}
	return Evaluate(ctx, InputFor(customer, tier, daysExpired)), nil
}

// InGrace reports whether a membership that ended daysExpired days ago still
// gives its benefits: the days of grace in the company's own rule. While the
// company has no such rule it is false and no record is read.
func InGrace(ctx context.Context, records Reader, member map[string]any, daysExpired int) (bool, error) {
	if daysExpired <= 0 {
		return false, nil
	}
	if own, err := runner.Own(ctx, Key); err != nil || !own {
		return false, err
	}
	rule, err := EvaluateMember(ctx, records, member, daysExpired)
	return rule.Covers(daysExpired), err
}

// related is the record id names, or nil when there is none.
func related(ctx context.Context, records Reader, entity string, id any) (map[string]any, error) {
	name := strings.TrimSpace(conv.AsString(id))
	if name == "" {
		return nil, nil
	}
	row, err := records.Get(ctx, entity, name)
	if apperr.IsNotFound(err) {
		return nil, nil
	}
	return row, err
}

// TierName is how the rule names a tier: its code, else its name.
func TierName(tier map[string]any) string {
	if code := strings.TrimSpace(conv.AsString(tier["tier_code"])); code != "" {
		return strings.ToLower(code)
	}
	return strings.ToLower(strings.TrimSpace(conv.AsString(tier["name"])))
}

// Names reports whether name, as the rule wrote it, is tier.
func Names(tier map[string]any, name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && (strings.EqualFold(name, strings.TrimSpace(conv.AsString(tier["tier_code"]))) ||
		strings.EqualFold(name, strings.TrimSpace(conv.AsString(tier["name"]))))
}

// Discount is the percentage tier gives a customer: the tier's own, unless the
// company's rule says that is the tier they qualify for, and then the rule's.
func (r Result) Discount(tier map[string]any) float64 {
	if r.Own && r.HasDiscount && (r.QualifiedTier == "" || Names(tier, r.QualifiedTier)) {
		return r.DiscountPercent
	}
	return conv.ToFloat64(tier["discount_percent"])
}
