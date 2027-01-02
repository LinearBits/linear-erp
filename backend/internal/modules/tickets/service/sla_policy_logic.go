package service

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	ticketstypes "github.com/LinearBits/linear-erp/internal/modules/tickets/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/supportsla"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const ticketSLAPolicyLogicKey = "support.sla_policy"

// slaInputs are the fields of a ticket the rule reads.
var slaInputs = []string{"priority", "category", "customer_id", "channel", "opened_at"}

// slaAnswers are the parts of raw_payload.sla_policy each answer replaces.
// own_rule marks the answer of a rule the company published: the example every
// company starts with moves no target of a stored ticket and calls nobody.
var slaAnswers = []string{
	"first_response_hours", "first_response_due_at", "resolution_hours", "resolution_due_at", "escalation_role", "own_rule",
}

func lowered(v any) string { return strings.ToLower(strings.TrimSpace(conv.AsString(v))) }

// customerStanding is the loyalty tier of the ticket's customer and the status
// staff gave them (active, vip, blocked), both in lower case.
func (s *Service) customerStanding(ctx context.Context, data map[string]any) (tier, status string) {
	var customer map[string]any
	if id := strings.TrimSpace(conv.AsString(data["customer_id"])); id != "" && s != nil && s.deps.CRUD != nil {
		customer, _ = s.deps.CRUD.Get(ctx, "Customer", id)
	}
	tier = lowered(data["customer_tier"])
	for _, field := range []string{"customer_tier", "loyalty_tier", "tier"} {
		if tier == "" {
			tier = lowered(customer[field])
		}
	}
	return tier, lowered(customer["status"])
}

// applySLAPolicy evaluates support.sla_policy on an open/pending ticket,
// storing SLA targets and decision provenance in raw_payload. It reports
// whether the rule answered.
func (s *Service) applySLAPolicy(ctx context.Context, data map[string]any) bool {
	return s.applySLAPolicyIfOwn(ctx, data, false)
}

func (s *Service) applySLAPolicyIfOwn(ctx context.Context, data map[string]any, requireOwn bool) bool {
	if data == nil {
		return false
	}
	if status := lowered(data["status"]); status == "resolved" || status == "closed" {
		return false
	}
	policyCtx, decisions := logicinvoke.WithDecisions(ctx)
	priority := lowered(data["priority"])
	if priority == "" {
		priority = "normal"
	}
	tier, standing := s.customerStanding(ctx, data)
	r, ok := logicinvoke.ResolveOptional(policyCtx, ticketSLAPolicyLogicKey, map[string]any{
		"priority":        priority,
		"category":        lowered(data["category"]),
		"customer_tier":   tier,
		"customer_status": standing,
		"channel":         lowered(data["channel"]),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return false
	}
	if requireOwn && !r.Source.Own() {
		return false
	}
	opened := conv.ToTime(data["opened_at"])
	if opened.IsZero() {
		opened = conv.ToTime(data["created_at"])
	}
	if opened.IsZero() {
		opened = time.Now().UTC()
	}
	stored, _ := conv.JSONObject(data["raw_payload"])
	payload, sla := map[string]any{}, map[string]any{}
	maps.Copy(payload, stored)
	maps.Copy(sla, storedSLA(data))
	for _, field := range slaAnswers {
		delete(sla, field)
	}
	if firstResp, found := logicinvoke.FloatOutput(r.Output, "first_response_hours"); found && firstResp > 0 {
		sla["first_response_hours"] = firstResp
		sla["first_response_due_at"] = opened.UTC().Add(time.Duration(firstResp * float64(time.Hour))).Format(time.RFC3339)
	}
	if resHours, found := logicinvoke.FloatOutput(r.Output, "resolution_hours"); found && resHours > 0 {
		sla["resolution_hours"] = resHours
		sla["resolution_due_at"] = opened.UTC().Add(time.Duration(resHours * float64(time.Hour))).Format(time.RFC3339)
	}
	if escRole, found := logicinvoke.StringOutput(r.Output, "escalation_role"); found {
		sla["escalation_role"] = escRole
	}
	if r.Source.Own() {
		sla["own_rule"] = true
	}
	payload["sla_policy"] = sla
	data["raw_payload"] = payload
	if raw, ok := logicinvoke.PayloadWithDecisions(data["raw_payload"], decisions.List()); ok {
		data["raw_payload"] = raw
	}
	return true
}

// storedSLA is the answer of the rule kept on a ticket.
func storedSLA(ticket map[string]any) map[string]any {
	payload, _ := conv.JSONObject(ticket["raw_payload"])
	sla, _ := conv.JSONObject(payload["sla_policy"])
	return sla
}

// ownSLARule reports whether the company wrote the rule that runs.
func ownSLARule(ctx context.Context) bool {
	own, err := runner.Own(ctx, ticketSLAPolicyLogicKey)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "tickets.sla_policy.read_failed", logging.ErrorAttr(err))
	}
	return err == nil && own
}

func underOwnRule(ticket map[string]any) bool { return conv.ToBool(storedSLA(ticket)["own_rule"]) }

// refreshSLA adds new targets to patch when it changes what the company's own
// rule reads of an open ticket: one made urgent is due when an urgent one is.
// It runs before the patch is settled, as a save keeps nothing that is added
// to it later.
func (s *Service) refreshSLA(ctx context.Context, id string, patch map[string]any) error {
	named := func(field string) bool { _, set := patch[field]; return set }
	if crud.IsLifecyclePersist(ctx) || !slices.ContainsFunc(slaInputs, named) {
		return nil
	}
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, ticketstypes.EntityTicket, map[string]any{"id": id}, 1, 0)
	if err != nil || len(rows) == 0 || len(entitypolicy.ChangedFields(rows[0], patch, slaInputs)) == 0 {
		return err
	}
	if !ownSLARule(ctx) && !underOwnRule(rows[0]) {
		return nil
	}
	ticket := maps.Clone(rows[0])
	maps.Copy(ticket, patch)
	supportsla.ClampOpenedAt(ticket)
	if s.applySLAPolicy(ctx, ticket) {
		patch["raw_payload"] = ticket["raw_payload"]
	}
	return nil
}
