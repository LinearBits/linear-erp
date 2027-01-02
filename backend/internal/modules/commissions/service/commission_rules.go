package service

import (
	"context"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	commissionTypePercentage  = "percentage"
	commissionTypeFixedAmount = "fixed_amount"
	commissionTypeTiered      = "tiered"

	commissionSourceLogic        = "logic"
	commissionSourceLogicDefault = "logic_default"
	commissionSourceRule         = "rule"
)

type commissionRule struct {
	ID     string
	Name   string
	RoleID string
	// RoleCode is the rule role's code (roles.role_code, e.g. "sales_rep"):
	// users hold built-in roles by type (user_roles.role_type), not by id.
	RoleCode     string
	SalesChannel string
	// EarnOn is when an invoice earns by the rule; blank, invoices do not count.
	EarnOn        string
	Type          string
	Rate          float64
	EffectiveFrom time.Time
}

// commissionCalcInput is what a sale or an invoice contributes to the
// commission decision.
type commissionCalcInput struct {
	EmployeeID   string
	SaleID       string
	InvoiceID    string
	SalesChannel string
	Base         float64 // pre-tax, post-discount sale amount
	EffectiveAt  time.Time
	// EffectiveDay is the company's day the rule must be in force on, in place
	// of EffectiveAt, for a document that is dated and not timed.
	EffectiveDay time.Time
	// Decimals of the company currency the commission is rounded to.
	Decimals int
}

type commissionCalc struct {
	Amount           float64
	Tier             string
	LogicRuleID      string
	CommissionRuleID string
	// RuleName, RuleType and RuleRate describe the CommissionRule applied
	// (RuleRate is a percent, or the fixed amount, as the rule stores it).
	RuleName  string
	RuleType  string
	RuleRate  float64
	UsedLogic bool
	Source    string
	// EarnOn is when an invoice earns this (only for an invoice).
	EarnOn string
}

// describe writes how the amount was arrived at on the entry that pays it.
func (c commissionCalc) describe(entry map[string]any) {
	setIfNotEmpty(entry, "logic_tier", c.Tier)
	setIfNotEmpty(entry, "logic_rule_id", c.LogicRuleID)
	setIfNotEmpty(entry, "commission_rule_id", c.CommissionRuleID)
}

// isExplicitLogicSource reports whether a logic result came from a table the
// tenant or company published. The platform table ("Platform default for
// commissions.calculate", seeded everywhere) is a default like the built-in
// one: it must not override the company's own commission rules.
func isExplicitLogicSource(src logicinvoke.Source) bool {
	switch src {
	case logicinvoke.SourceCompany, logicinvoke.SourceTenant:
		return true
	default:
		return false
	}
}

func fromLogic(l commissionLogicResult, source string, decimals int) commissionCalc {
	return commissionCalc{
		Amount:      money.Round(l.Amount, decimals),
		Tier:        l.Tier,
		LogicRuleID: l.RuleID,
		UsedLogic:   true,
		Source:      source,
	}
}

// calculate resolves the commission for one sale and employee. A published
// commissions.calculate table overrides everything; otherwise the most specific
// active CommissionRule applies. The built-in default table is used only when
// the company has no active rules at all, not even one that is not in force
// yet (and for "tiered" rules, whose tiers live in that table).
func (s *Service) calculate(ctx context.Context, in commissionCalcInput) (commissionCalc, error) {
	if strings.TrimSpace(in.EmployeeID) == "" || in.Base <= 0 {
		return commissionCalc{}, nil
	}
	rules, configured, err := s.loadRules(ctx, in)
	if err != nil {
		return commissionCalc{}, err
	}
	rule, covered, err := s.coveringRule(ctx, in, rules)
	if err != nil {
		return commissionCalc{}, err
	}
	// A published table says how much an invoice pays; whether it counts, and
	// when, is still its rule's to say.
	invoice := in.SalesChannel == salesChannelInvoice
	if !invoice {
		rule.EarnOn = ""
	}
	probeCtx, probeDecisions := logicinvoke.WithDecisions(ctx)
	logic := evaluateCommissionLogic(probeCtx, in, rule.Type)
	if logic.Used && isExplicitLogicSource(logic.Source) && (covered || !invoice) {
		logicinvoke.ReplayDecisions(ctx, probeDecisions.List())
		out := fromLogic(logic, commissionSourceLogic, in.Decimals)
		out.EarnOn = rule.EarnOn
		return out, nil
	}
	if !covered {
		// A company whose active rules do not apply yet (dated in the future,
		// or with no rate) set its commission up: it pays nothing meanwhile,
		// not the built-in default table.
		if len(rules) == 0 && logic.Used && !configured && !invoice {
			logicinvoke.ReplayDecisions(ctx, probeDecisions.List())
			return fromLogic(logic, commissionSourceLogicDefault, in.Decimals), nil
		}
		return commissionCalc{}, nil
	}
	if rule.Type == commissionTypeTiered {
		if !logic.Used {
			return commissionCalc{}, nil
		}
		out := fromLogic(logic, commissionSourceRule, in.Decimals)
		out.EarnOn = rule.EarnOn
		out.CommissionRuleID, out.RuleName, out.RuleType = rule.ID, rule.Name, rule.Type
		return out, nil
	}
	return commissionCalc{
		Amount:           rule.amount(in.Base, in.Decimals),
		CommissionRuleID: rule.ID,
		RuleName:         rule.Name,
		RuleType:         rule.Type,
		RuleRate:         rule.Rate,
		Source:           commissionSourceRule,
		EarnOn:           rule.EarnOn,
	}, nil
}

// coveringRule is the commission rule that applies to what in describes, if
// one of rules does.
func (s *Service) coveringRule(ctx context.Context, in commissionCalcInput, rules []commissionRule) (commissionRule, bool, error) {
	var roles map[string]struct{}
	if rulesNeedRoles(rules) {
		var err error
		if roles, err = s.employeeRoleIDs(ctx, in.EmployeeID); err != nil {
			return commissionRule{}, false, err
		}
		if err := s.resolveRuleRoleCodes(ctx, rules); err != nil {
			return commissionRule{}, false, err
		}
	}
	rule, ok := selectCommissionRule(rules, roles, in.SalesChannel)
	return rule, ok, nil
}

func (r commissionRule) amount(base float64, decimals int) float64 {
	switch r.Type {
	case commissionTypeFixedAmount:
		return money.Round(r.Rate, decimals)
	default:
		return money.Round(base*r.Rate/100, decimals)
	}
}

func rulesNeedRoles(rules []commissionRule) bool {
	for _, r := range rules {
		if r.RoleID != "" {
			return true
		}
	}
	return false
}

// selectCommissionRule picks the most specific applicable rule: role+channel,
// then role, then channel, then a catch-all. Ties go to the latest
// effective_from, then the lowest id so the choice is deterministic.
func selectCommissionRule(rules []commissionRule, roles map[string]struct{}, channel string) (commissionRule, bool) {
	channel = strings.ToLower(strings.TrimSpace(channel))
	type scored struct {
		rule  commissionRule
		score int
	}
	var candidates []scored
	for _, r := range rules {
		score := 0
		if r.RoleID != "" {
			_, byID := roles[r.RoleID]
			_, byCode := roles[roleCodeKey(r.RoleCode)]
			if !byID && (r.RoleCode == "" || !byCode) {
				continue
			}
			score += 2
		}
		if r.SalesChannel != "" {
			if channel == "" || !strings.EqualFold(r.SalesChannel, channel) {
				continue
			}
			score++
		}
		candidates = append(candidates, scored{rule: r, score: score})
	}
	if len(candidates) == 0 {
		return commissionRule{}, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if !a.rule.EffectiveFrom.Equal(b.rule.EffectiveFrom) {
			return a.rule.EffectiveFrom.After(b.rule.EffectiveFrom)
		}
		return a.rule.ID < b.rule.ID
	})
	return candidates[0].rule, true
}

// parseActiveRules keeps rules that are active, not archived/voided/deleted,
// and already effective at now.
func parseActiveRules(rows []map[string]any, now time.Time) []commissionRule {
	return parseActiveRulesWithContext(context.Background(), rows, now)
}

func parseActiveRulesWithContext(ctx context.Context, rows []map[string]any, now time.Time) []commissionRule {
	out := make([]commissionRule, 0, len(rows))
	for _, row := range rows {
		if !isLiveActiveRule(row) {
			continue
		}
		r := commissionRule{
			ID:           strings.TrimSpace(conv.AsString(row["id"])),
			Name:         strings.TrimSpace(conv.AsString(row["name"])),
			RoleID:       strings.TrimSpace(conv.AsString(row["role_id"])),
			SalesChannel: strings.TrimSpace(conv.AsString(row["sales_channel"])),
			EarnOn:       strings.TrimSpace(conv.AsString(row["earn_on"])),
			Type:         strings.ToLower(strings.TrimSpace(conv.AsString(row["commission_type"]))),
			Rate:         conv.ToFloat64(row["rate_percent"]),
		}
		if r.Type == "" {
			r.Type = commissionTypePercentage
		}
		if r.Type != commissionTypePercentage && r.Type != commissionTypeFixedAmount && r.Type != commissionTypeTiered {
			continue
		}
		if r.Type != commissionTypeTiered && r.Rate <= 0 {
			continue
		}
		if raw := strings.TrimSpace(conv.AsString(row["effective_from"])); raw != "" {
			if len(raw) >= 10 {
				raw = raw[:10]
			}
			from, err := time.Parse("2006-01-02", raw)
			if err != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "commissions.rule_skipped_invalid_effective_from",
					logging.ErrorAttr(err),
					slog.String("commission_rule_id", r.ID),
					slog.String("raw_effective_from", raw),
					slog.String(logging.FieldFailureLocation, "commissions.service.parseActiveRules"),
					slog.String(logging.FieldFailureReason, "invalid_effective_from"),
					slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
				)
				continue
			}
			if from.After(now) {
				continue
			}
			r.EffectiveFrom = from
		}
		out = append(out, r)
	}
	return out
}

func (s *Service) loadActiveRules(ctx context.Context) ([]commissionRule, error) {
	rules, _, err := s.loadRules(ctx, commissionCalcInput{})
	return rules, err
}

// coversChannel reports whether a rule can pay for what is sold in a channel:
// for an invoice, one that says when it earns; for a sale, any not for invoices
// alone.
func coversChannel(row map[string]any, channel string) bool {
	if channel == salesChannelInvoice {
		return strings.TrimSpace(conv.AsString(row["earn_on"])) != ""
	}
	return !strings.EqualFold(strings.TrimSpace(conv.AsString(row["sales_channel"])), salesChannelInvoice)
}

// loadRules returns the company's active rules for the channel and day of in,
// and whether the company has any active rule for the channel at all
// (configured): one that is not in force yet still means the company defined
// its own commission.
func (s *Service) loadRules(ctx context.Context, in commissionCalcInput) (rules []commissionRule, configured bool, err error) {
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.CompanyID) == "" {
		return nil, false, nil
	}
	crudPort := s.deps.CRUD
	rows, _, err := crudPort.List(ctx, commissionstypes.EntityCommissionRule, map[string]any{
		"tenant_id":  scope.TenantID,
		"company_id": scope.CompanyID,
		"status":     "active",
	}, 500, 0)
	rows = slices.DeleteFunc(rows, func(row map[string]any) bool { return !coversChannel(row, in.SalesChannel) })
	if err != nil || len(rows) == 0 {
		return nil, false, err
	}
	for _, row := range rows {
		if isLiveActiveRule(row) {
			configured = true
			break
		}
	}
	if !in.EffectiveDay.IsZero() {
		return parseActiveRulesWithContext(ctx, rows, in.EffectiveDay), configured, nil
	}
	company, err := crudPort.Get(ctx, "Company", scope.CompanyID)
	if err != nil {
		return nil, false, err
	}
	effectiveAt := in.EffectiveAt
	if effectiveAt.IsZero() {
		effectiveAt = s.deps.Now(ctx)
	}
	return parseActiveRulesWithContext(ctx, rows, companyDate(effectiveAt, conv.AsString(company["timezone"]))), configured, nil
}

// isLiveActiveRule reports a rule row that is active and not archived, voided
// or deleted.
func isLiveActiveRule(row map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(conv.AsString(row["status"])), "active") &&
		!conv.ToBool(row["archived"]) && !conv.ToBool(row["voided"]) &&
		strings.TrimSpace(conv.AsString(row["deleted_at"])) == ""
}

// companyDate is the calendar date of now in the company timezone (UTC when
// unset), as the UTC midnight an effective_from date parses to: a rule
// effective today applies all of the company's day.
func companyDate(now time.Time, timezone string) time.Time {
	return companyday.Date(now, companyday.LocationNamed(timezone))
}

// roleCodeKey is how a role held by type sits in the employee's role set.
func roleCodeKey(code string) string { return "role:" + strings.ToLower(strings.TrimSpace(code)) }

// resolveRuleRoleCodes reads the code of each rule's role, so a rule for a
// built-in role (Sales Representative) matches the users holding that role
// type.
func (s *Service) resolveRuleRoleCodes(ctx context.Context, rules []commissionRule) error {
	codes := make(map[string]string)
	var ids []string
	for _, rule := range rules {
		if _, seen := codes[rule.RoleID]; rule.RoleID != "" && !seen {
			codes[rule.RoleID] = ""
			ids = append(ids, rule.RoleID)
		}
	}
	scope := tenant.FromContext(ctx)
	for batch := range slices.Chunk(ids, pagination.InternalScanBatch) {
		filters := map[string]any{
			"id":               map[string]any{"$in": batch},
			"include_archived": true,
			"__skip_total":     true,
			"__fields":         []string{"id", "tenant_id", "company_id", "role_code"},
		}
		if scope.TenantID != "" {
			filters["tenant_id"] = scope.TenantID
		}
		rows, _, err := s.deps.CRUD.List(ctx, "Role", filters, int32(len(batch)), 0)
		if err != nil {
			return err
		}
		for _, role := range rows {
			// List includes tenant-wide roles. Get permits only the current company
			// and platform roles with both scope columns null.
			global := role["tenant_id"] == nil && role["company_id"] == nil
			if !rowInScope(role, scope) || (!global && scope.CompanyID != "" && role["company_id"] != scope.CompanyID) {
				continue
			}
			// Custom roles match by ID only, never through their base role.
			codes[conv.AsString(role["id"])] = strings.TrimSpace(conv.AsString(role["role_code"]))
		}
	}
	for i := range rules {
		if rules[i].RoleID != "" {
			rules[i].RoleCode = codes[rules[i].RoleID]
		}
	}
	return nil
}

// employeeRoleIDs returns the role ids (and, as roleCodeKey, the role
// types) assigned to the sale's rep. The rep id
// on a sale is the cashier (a user id); an Employee id is also accepted and
// mapped to its linked user.
func (s *Service) employeeRoleIDs(ctx context.Context, employeeID string) (map[string]struct{}, error) {
	scope := tenant.FromContext(ctx)
	crudPort := s.deps.CRUD
	userIDs := []string{employeeID}
	if emp, getErr := crudPort.Get(ctx, "Employee", employeeID); getErr == nil {
		if uid := strings.TrimSpace(conv.AsString(emp["user_id"])); uid != "" && uid != employeeID {
			userIDs = append(userIDs, uid)
		}
	} else if !apperr.IsNotFound(getErr) {
		return nil, getErr
	}
	roles := make(map[string]struct{})
	for _, uid := range userIDs {
		rows, _, listErr := crudPort.List(ctx, "UserRole", map[string]any{
			"tenant_id":    scope.TenantID,
			"auth_user_id": uid,
		}, 100, 0)
		if listErr != nil {
			return nil, listErr
		}
		for _, row := range rows {
			if v, ok := row["is_active"]; ok && v != nil && !conv.ToBool(v) {
				continue
			}
			if strings.TrimSpace(conv.AsString(row["deleted_at"])) != "" {
				continue
			}
			if cid := strings.TrimSpace(conv.AsString(row["company_id"])); cid != "" && cid != scope.CompanyID {
				continue
			}
			if rid := strings.TrimSpace(conv.AsString(row["role_id"])); rid != "" {
				roles[rid] = struct{}{}
			}
			if code := strings.TrimSpace(conv.AsString(row["role_type"])); code != "" {
				roles[roleCodeKey(code)] = struct{}{}
			}
		}
	}
	return roles, nil
}
