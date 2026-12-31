package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
)

const (
	mlPredictionsToolName = "ml_predictions"
	flagAnomalyToolName   = "flag_anomaly"
	proposeActionToolName = "propose_action"

	maxAssistCallouts  = 8
	maxAssistProposals = 6
	maxPrefillEntries  = 12
)

var safeERPPathRE = regexp.MustCompile(`^/erp/[a-z0-9][a-z0-9/_-]{0,120}$`)

// sanitizeERPPath accepts only relative in-app /erp/... paths without traversal,
// query strings, schemes, or double slashes.
func sanitizeERPPath(raw string) (string, bool) {
	p := strings.TrimSpace(raw)
	if p == "" || strings.Contains(p, "..") || strings.Contains(p, "//") {
		return "", false
	}
	if !safeERPPathRE.MatchString(p) {
		return "", false
	}
	return p, true
}

func clipText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

// assistExtras collects structured callouts and confirmable draft proposals
// emitted by Claude during one assistant exchange.
type assistExtras struct {
	mu        sync.Mutex
	callouts  []types.AssistCallout
	proposals []types.AssistProposal
}

func (e *assistExtras) addCallout(c types.AssistCallout) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.callouts) >= maxAssistCallouts {
		return false
	}
	e.callouts = append(e.callouts, c)
	return true
}

func (e *assistExtras) addProposal(p types.AssistProposal) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.proposals) >= maxAssistProposals {
		return false
	}
	e.proposals = append(e.proposals, p)
	return true
}

func (e *assistExtras) snapshot() ([]types.AssistCallout, []types.AssistProposal) {
	e.mu.Lock()
	defer e.mu.Unlock()
	callouts := append([]types.AssistCallout(nil), e.callouts...)
	proposals := append([]types.AssistProposal(nil), e.proposals...)
	return callouts, proposals
}

type mlPredictionsTool struct {
	reader *PredictionReader
	log    *lookupLog
	budget *lookupBudget
}

func (t mlPredictionsTool) Name() string { return mlPredictionsToolName }
func (t mlPredictionsTool) Description() string {
	return "Read stored ML prediction scores and summaries for this company (for example anomaly.ap_anomaly, churn.customer_churn, demand forecasts, or cash risk). Cite the task name, score, and entity when referencing a prediction."
}

func (t mlPredictionsTool) InputSchema() anthropic.BetaToolInputSchemaParam {
	return anthropic.BetaToolInputSchemaParam{
		Properties: map[string]any{
			"task":        map[string]any{"type": "string", "description": "Optional ML task name filter (e.g. anomaly.ap_anomaly)."},
			"entity_type": map[string]any{"type": "string", "description": "Optional entity type filter (e.g. Bill, Customer, Product)."},
			"limit":       wholeInput("Maximum prediction rows to return (default 20).", 1, 50),
		},
		ExtraFields: map[string]any{"additionalProperties": false},
	}
}

func (t mlPredictionsTool) Execute(ctx context.Context, input json.RawMessage) ([]anthropic.BetaToolResultBlockParamContentUnion, error) {
	var asked struct {
		Task       string `json:"task"`
		EntityType string `json:"entity_type"`
		Limit      int    `json:"limit"`
	}
	if len(input) > 0 {
		if err := json.Unmarshal(input, &asked); err != nil {
			t.log.record(mlPredictionsToolName, input, lookupOutcome{failure: "The inputs were not readable."})
			return nil, errors.New("the inputs must be a JSON object")
		}
	}
	release, err := t.budget.take(ctx)
	if err != nil {
		t.log.record(mlPredictionsToolName, input, lookupOutcome{failure: err.Error()})
		return nil, err
	}
	defer release()
	limit := asked.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := t.reader.List(ctx, asked.Task, asked.EntityType, "", limit)
	if err != nil {
		failure := lookupFailure(err)
		t.log.record(mlPredictionsToolName, input, lookupOutcome{failure: failure})
		return nil, errors.New(failure)
	}
	summary, err := t.reader.Summary(ctx)
	if err != nil {
		failure := lookupFailure(err)
		t.log.record(mlPredictionsToolName, input, lookupOutcome{failure: failure})
		return nil, errors.New(failure)
	}
	text, partial := fitJSON(map[string]any{"summary": summary, "predictions": rows}, lookupResultBudget)
	t.log.record(mlPredictionsToolName, input, lookupOutcome{partial: partial})
	return []anthropic.BetaToolResultBlockParamContentUnion{{OfText: &anthropic.BetaTextBlockParam{Text: text}}}, nil
}

type flagAnomalyTool struct {
	extras *assistExtras
}

func (t flagAnomalyTool) Name() string { return flagAnomalyToolName }
func (t flagAnomalyTool) Description() string {
	return "Highlight an outlier, overdue spike, budget overrun, negative margin, or high ML anomaly/churn score as a structured callout card in the response."
}

func (t flagAnomalyTool) InputSchema() anthropic.BetaToolInputSchemaParam {
	return anthropic.BetaToolInputSchemaParam{
		Properties: map[string]any{
			"title":       map[string]any{"type": "string", "description": "Short headline for the anomaly."},
			"detail":      map[string]any{"type": "string", "description": "Concise explanation citing exact figures from lookups."},
			"severity":    map[string]any{"type": "string", "enum": []string{"info", "warn", "bad"}, "description": "How urgent the anomaly is."},
			"metric":      map[string]any{"type": "string", "description": "Optional short metric badge (e.g. '91% score', '+34% overdue')."},
			"target_path": map[string]any{"type": "string", "description": "Optional safe in-app ERP route starting with /erp/ (e.g. /erp/finance/bills)."},
		},
		Required:    []string{"title", "detail", "severity"},
		ExtraFields: map[string]any{"additionalProperties": false},
	}
}

func (t flagAnomalyTool) Execute(_ context.Context, input json.RawMessage) ([]anthropic.BetaToolResultBlockParamContentUnion, error) {
	var in struct {
		Title      string `json:"title"`
		Detail     string `json:"detail"`
		Severity   string `json:"severity"`
		Metric     string `json:"metric"`
		TargetPath string `json:"target_path"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, errors.New("invalid anomaly payload")
	}
	title := clipText(in.Title, 120)
	detail := clipText(in.Detail, 400)
	if title == "" || detail == "" {
		return nil, errors.New("title and detail are required")
	}
	severity := strings.ToLower(strings.TrimSpace(in.Severity))
	if severity != "info" && severity != "warn" && severity != "bad" {
		severity = "warn"
	}
	target := ""
	if strings.TrimSpace(in.TargetPath) != "" {
		var ok bool
		target, ok = sanitizeERPPath(in.TargetPath)
		if !ok {
			return nil, errors.New("target_path must be a relative /erp/... path")
		}
	}
	if !t.extras.addCallout(types.AssistCallout{
		Title: title, Detail: detail, Severity: severity,
		Metric: clipText(in.Metric, 48), TargetPath: target,
	}) {
		return nil, errors.New("maximum anomaly callouts reached for this answer")
	}
	return []anthropic.BetaToolResultBlockParamContentUnion{{OfText: &anthropic.BetaTextBlockParam{Text: `{"recorded":true}`}}}, nil
}

type proposeActionTool struct {
	extras *assistExtras
}

func (t proposeActionTool) Name() string { return proposeActionToolName }
func (t proposeActionTool) Description() string {
	return "Propose a safe, non-mutating draft action card that the user can review and click to open in the ERP. Never claims the action was executed."
}

func (t proposeActionTool) InputSchema() anthropic.BetaToolInputSchemaParam {
	return anthropic.BetaToolInputSchemaParam{
		Properties: map[string]any{
			"title":       map[string]any{"type": "string", "description": "Action label (e.g. 'Draft purchase order for low stock')."},
			"description": map[string]any{"type": "string", "description": "Why this draft helps and what the user should verify."},
			"entity":      map[string]any{"type": "string", "description": "Optional ERP entity name (e.g. PurchaseOrder, Invoice, Bill)."},
			"target_path": map[string]any{"type": "string", "description": "Safe relative in-app route starting with /erp/ (e.g. /erp/purchasing/orders)."},
			"prefill":     map[string]any{"type": "object", "description": "Optional short string hints to show on the draft card."},
		},
		Required:    []string{"title", "description", "target_path"},
		ExtraFields: map[string]any{"additionalProperties": false},
	}
}

func (t proposeActionTool) Execute(_ context.Context, input json.RawMessage) ([]anthropic.BetaToolResultBlockParamContentUnion, error) {
	var in struct {
		Title       string            `json:"title"`
		Description string            `json:"description"`
		Entity      string            `json:"entity"`
		TargetPath  string            `json:"target_path"`
		Prefill     map[string]string `json:"prefill"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, errors.New("invalid proposal payload")
	}
	title := clipText(in.Title, 120)
	desc := clipText(in.Description, 400)
	target, ok := sanitizeERPPath(in.TargetPath)
	if !ok {
		return nil, errors.New("target_path must be a relative /erp/... path")
	}
	if title == "" || desc == "" {
		return nil, errors.New("title and description are required")
	}
	var prefill map[string]string
	if len(in.Prefill) > 0 {
		prefill = make(map[string]string, min(len(in.Prefill), maxPrefillEntries))
		for k, v := range in.Prefill {
			if len(prefill) >= maxPrefillEntries {
				break
			}
			key := clipText(k, 40)
			if key != "" {
				prefill[key] = clipText(v, 160)
			}
		}
	}
	if !t.extras.addProposal(types.AssistProposal{
		Title: title, Description: desc, Entity: clipText(in.Entity, 60),
		TargetPath: target, Prefill: prefill,
	}) {
		return nil, errors.New("maximum draft proposals reached for this answer")
	}
	return []anthropic.BetaToolResultBlockParamContentUnion{{OfText: &anthropic.BetaTextBlockParam{Text: `{"proposed":true,"executed":false}`}}}, nil
}
