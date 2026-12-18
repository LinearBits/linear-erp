package logicinvoke

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
)

// DecisionsField is the raw_payload key a record stores its rule decisions under.
const DecisionsField = "logic_applied"

// Decision is one business rule the company published that decided part of a
// record. Records store them under raw_payload "logic_applied"; the screens
// show a badge per rule that links to it.
type Decision struct {
	Key string `json:"key"`
	// Source is the tier the published rule came from: company or tenant.
	Source string `json:"source"`
	// Revision is the company's published revision number (0 for a tenant rule).
	Revision int    `json:"revision,omitempty"`
	Outcome  string `json:"outcome"`
}

// Decisions collects the rules evaluated under one context, one entry per
// rule key (the latest outcome wins).
type Decisions struct {
	mu   sync.Mutex
	list []Decision
}

type decisionsKey struct{}

// WithDecisions returns a context whose logic evaluations are recorded on the
// returned collector. Start a fresh one per attempt of a transaction. It also
// starts the operation's rule cache (unless ctx already carries one), so the
// rules the operation evaluates read their definitions once.
func WithDecisions(ctx context.Context) (context.Context, *Decisions) {
	d := &Decisions{}
	return context.WithValue(rulecache.With(ctx), decisionsKey{}, d), d
}

// List returns the recorded decisions in evaluation order; nil when none.
func (d *Decisions) List() []Decision {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.list) == 0 {
		return nil
	}
	return append([]Decision(nil), d.list...)
}

func (d *Decisions) add(next Decision) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.list = MergeDecisions(d.list, next)
}

// MergeDecisions adds next to list, replacing an entry for the same key.
func MergeDecisions(list []Decision, next ...Decision) []Decision {
	out := append([]Decision(nil), list...)
	for _, n := range next {
		replaced := false
		for i := range out {
			if out[i].Key == n.Key {
				out[i] = n
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, n)
		}
	}
	return out
}

// PayloadWithDecisions returns a copy of a stored raw_payload with add merged
// into its decisions; ok is false (nothing to write) when add is empty.
func PayloadWithDecisions(raw any, add []Decision) (map[string]any, bool) {
	if len(add) == 0 {
		return nil, false
	}
	out := map[string]any{}
	for k, v := range payloadObject(raw) {
		out[k] = v
	}
	out[DecisionsField] = MergeDecisions(DecisionsFromPayload(raw), add...)
	return out, true
}

func payloadObject(raw any) map[string]any {
	obj, _ := conv.JSONObject(raw)
	return obj
}

// DecisionsFromPayload reads the decisions a stored raw_payload carries.
func DecisionsFromPayload(raw any) []Decision {
	entries, ok := payloadObject(raw)[DecisionsField]
	if !ok || entries == nil {
		return nil
	}
	blob, err := json.Marshal(entries)
	if err != nil {
		return nil
	}
	var out []Decision
	if json.Unmarshal(blob, &out) != nil {
		return nil
	}
	return out
}

// recordDecision notes a successful evaluation of a rule the company or
// tenant published. The platform's built-in defaults are not recorded: they
// are how the product behaves when nobody set a rule.
func recordDecision(ctx context.Context, logicKey string, r ResolveResult) {
	if !r.UsedLogic || r.Error != "" {
		return
	}
	RecordDecision(ctx, logicKey, r.Source, int(conv.ToFloat64(r.Trace["revision"])), r.Output)
}

// RecordDecision notes, on the collector of ctx, that the rule logicKey
// answered output from the given tier and company revision. Resolve records
// its own evaluations; a caller that ran the rule another way (a process run
// that paused at its wait step) records them here. Platform defaults are not
// recorded, as in recordDecision.
func RecordDecision(ctx context.Context, logicKey string, source Source, revision int, output map[string]any) {
	d, _ := ctx.Value(decisionsKey{}).(*Decisions)
	if d == nil || len(output) == 0 {
		return
	}
	if source != SourceCompany && source != SourceTenant {
		return
	}
	entry := Decision{Key: logicKey, Source: string(source), Outcome: decisionOutcome(output)}
	if source == SourceCompany {
		entry.Revision = revision
	}
	d.add(entry)
}

// ReplayDecisions appends previously captured decisions onto the collector in
// ctx (used when a module probes a rule before deciding whether it wins).
func ReplayDecisions(ctx context.Context, list []Decision) {
	d, _ := ctx.Value(decisionsKey{}).(*Decisions)
	if d == nil || len(list) == 0 {
		return
	}
	for _, entry := range list {
		d.add(entry)
	}
}

// decisionOutcome is a short token for what the rule answered.
func decisionOutcome(out map[string]any) string {
	if v, ok := out["valid"].(bool); ok {
		return pick(v, "valid", "rejected")
	}
	if v, ok := out["allowed"].(bool); ok {
		if v && truthy(out, "require_manager", "requires_manager", "requires_manager_pin", "requires_approval") {
			return "manager_required"
		}
		if action, ok := out["action"].(string); ok && strings.TrimSpace(action) != "" {
			return strings.TrimSpace(action)
		}
		return pick(v, "allowed", "refused")
	}
	if v, ok := out["approved"].(bool); ok {
		return pick(v, "approved", "declined")
	}
	if truthy(out, "auto_approve") {
		return "auto_approved"
	}
	if truthy(out, "require_manager", "requires_manager", "requires_manager_pin", "requires_approval") {
		return "manager_required"
	}
	if action, ok := out["variance_action"].(string); ok && strings.TrimSpace(action) != "" {
		return strings.TrimSpace(action)
	}
	if action, ok := out["action"].(string); ok && strings.TrimSpace(action) != "" {
		return strings.TrimSpace(action)
	}
	if v, ok := out["reorder"].(bool); ok {
		return pick(v, "reorder", "no_reorder")
	}
	if strategy, ok := out["strategy"].(string); ok && strings.TrimSpace(strategy) != "" {
		return strings.TrimSpace(strategy)
	}
	return "applied"
}

func truthy(out map[string]any, keys ...string) bool {
	for _, k := range keys {
		if v, ok := out[k].(bool); ok && v {
			return true
		}
	}
	return false
}

func pick(v bool, yes, no string) string {
	if v {
		return yes
	}
	return no
}
