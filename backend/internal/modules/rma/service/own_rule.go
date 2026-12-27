package service

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ownRmaRule reports whether the company or the workspace wrote the return
// rule that runs. The platform's table is an example nobody here chose: it
// suggests terms when a request is submitted and holds nobody to them. A rule
// that cannot be read decides nothing.
func ownRmaRule(ctx context.Context) bool {
	own, err := runner.Own(ctx, rmaEligibilityPolicyLogicKey)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "rma.rule.read_failed",
			slog.String("logic_key", rmaEligibilityPolicyLogicKey), logging.ErrorAttr(err))
	}
	return err == nil && own
}

// daysUntilAsked counts the days from the purchase to the day the customer
// asked, both in the company's calendar, as the till counts them. known is
// false for a request that does not say when its goods were bought.
func (s *Service) daysUntilAsked(ctx context.Context, data, raw map[string]any, asked time.Time) (days float64, known bool, err error) {
	source := requestSource(data)
	entity, id, dates := "Sale", source.SaleID, []string{"sale_date", "created_at"}
	if source.InvoiceID != "" {
		entity, id, dates = "Invoice", source.InvoiceID, []string{"invoice_date", "issued_at", "created_at"}
	}
	if id == "" {
		days = rmaDaysSincePurchase(asked, data, raw)
		return days, days > 0, nil
	}
	// Whoever handles returns may not be allowed to open the sale: only the
	// rule learns its date.
	document, err := s.deps.CRUD.Get(ctx, entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return 0, false, fmt.Errorf("read when the goods were bought: %w", err)
	}
	for _, date := range dates {
		bought := conv.ToTime(document[date])
		if bought.IsZero() {
			continue
		}
		loc := companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
		since := companyday.Date(asked, loc).Sub(companyday.OfDocument(bought, loc))
		return max(0, since.Hours()/24), true, nil
	}
	return 0, false, nil
}

// askOwnRmaRule puts a submitted request to the company's own rule again: its
// lines may have changed since, and goods may arrive in another condition than
// the customer said. ruled is false without such a rule, and when it cannot
// answer.
func (s *Service) askOwnRmaRule(ctx context.Context, request map[string]any, items []map[string]any) (terms rmaEligibilityResult, ruled bool, err error) {
	if !ownRmaRule(ctx) {
		return terms, false, nil
	}
	asked := s.currentTime(ctx)
	if at := askedAt(request); at != nil {
		asked = *at
	}
	goods, err := asArrived(items)
	if err != nil {
		return terms, false, err
	}
	terms, err = s.askRmaEligibility(ctx, request, goods, len(goods), asked)
	return terms, terms.usedLogic, err
}

// asArrived is what came of a request's lines: how many, in the worst
// condition of them. While nothing did, it is what the customer asked for.
func asArrived(items []map[string]any) ([]map[string]any, error) {
	var out []map[string]any
	for _, item := range items {
		parts, err := partsOf(item)
		if err != nil {
			return nil, err
		}
		if len(parts) == 0 {
			continue
		}
		came := maps.Clone(item)
		came["quantity"], came["line_total"], came["condition"] = partsTotal(parts), nil, ""
		for _, p := range parts {
			if rmaConditionRank(p.Condition) > rmaConditionRank(conv.AsString(came["condition"])) {
				came["condition"] = p.Condition
			}
		}
		out = append(out, came)
	}
	if len(out) == 0 {
		return items, nil
	}
	return out, nil
}

// keepTerms writes what the rule decided on the request, where its page and
// whoever settles it find it.
func keepTerms(data map[string]any, terms rmaEligibilityResult) {
	payload, _ := conv.JSONObject(data["raw_payload"])
	kept := map[string]any{}
	maps.Copy(kept, payload)
	policy := map[string]any{"restocking_fee_pct": terms.restockingFeePct, "auto_approve": terms.autoApprove}
	if terms.resolution != "" {
		policy["resolution"] = terms.resolution
	}
	if terms.reason != "" {
		policy["reason"] = terms.reason
	}
	kept["eligibility_policy"] = policy
	data["raw_payload"] = kept
}

// ruleOutcomes are the outcomes a rule may mean by a word. Credit from a till
// sale is store credit, credit on an invoice is a credit note.
var ruleOutcomes = map[string][]string{
	"refund":       {plugincaps.ReturnOutcomeRefund},
	"credit":       {plugincaps.ReturnOutcomeStoreCredit, plugincaps.ReturnOutcomeCreditNote},
	"store_credit": {plugincaps.ReturnOutcomeStoreCredit, plugincaps.ReturnOutcomeCreditNote},
	"credit_note":  {plugincaps.ReturnOutcomeStoreCredit, plugincaps.ReturnOutcomeCreditNote},
	"replacement":  {plugincaps.ReturnOutcomeReplacement},
	"replace":      {plugincaps.ReturnOutcomeReplacement},
	"exchange":     {plugincaps.ReturnOutcomeReplacement},
}

var ruleOutcomeWords = map[string]string{
	plugincaps.ReturnOutcomeStoreCredit: "store credit",
	plugincaps.ReturnOutcomeCreditNote:  "a credit note",
	plugincaps.ReturnOutcomeReplacement: "a replacement",
}

// outcome is how the rule wants the return to end, empty when it does not say
// or the sale or invoice cannot end that way.
func (r rmaEligibilityResult) outcome(doc *plugincaps.ReturnDocument) string {
	word := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(r.resolution)), " ", "_")
	for _, outcome := range ruleOutcomes[word] {
		if slices.Contains(doc.Outcomes, outcome) {
			return outcome
		}
	}
	return ""
}

// refuseBetterTerms holds a settlement to the terms of the company's own rule.
// A higher fee, and credit where the rule would pay money, stay open to
// everybody. More than the rule gives takes whoever may lower a return's fee
// at the till.
func (s *Service) refuseBetterTerms(ctx context.Context, terms rmaEligibilityResult, doc *plugincaps.ReturnDocument, outcome string, fee float64) error {
	var refusal string
	switch ends := terms.outcome(doc); {
	case terms.refused:
		refusal = "your return rule does not allow this return" + terms.because() + "; only a supervisor or a manager can settle it, or close it with a reason"
	case fee < terms.restockingFeePct:
		refusal = fmt.Sprintf("your return rule keeps a %s%% restocking fee; only a supervisor or a manager can lower or waive it",
			strconv.FormatFloat(terms.restockingFeePct, 'f', -1, 64))
	case outcome == plugincaps.ReturnOutcomeRefund && ends != "" && ends != outcome:
		refusal = "your return rule gives " + ruleOutcomeWords[ends] + " here; only a supervisor or a manager can pay the money back"
	default:
		return nil
	}
	if s.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "pos", plugincaps.ActionApprove) == nil ||
		s.authz.CheckPermission(ctx, "return", plugincaps.ActionVoid) == nil {
		return nil
	}
	return logicinvoke.Refused(ctx, rmaEligibilityPolicyLogicKey, apperr.Forbidden(refusal))
}
