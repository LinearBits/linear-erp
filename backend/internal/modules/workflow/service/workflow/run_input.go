package workflowsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TriggerVault seals the trigger payload stored with a run and opens it again
// for a retry, bound to the owning company.
type TriggerVault interface {
	Encrypt(plaintext, companyID string) (string, error)
	Decrypt(ciphertext, companyID string) (string, error)
}

// runTrigger is the payload a run was started with and its kind ("" and nil
// for a run started without one).
type runTrigger struct {
	kind    string
	payload any
}

// triggerOf picks the trigger payload out of a run's env. The env carries at
// most one: each entry point sets its own.
func triggerOf(env nodes.Env) runTrigger {
	if env.ERPTrigger != nil {
		return runTrigger{wftypes.TriggerKindERPEvent, env.ERPTrigger}
	}
	if td, ok := env.HTTPTrigger.(*wfhttp.HTTPTriggerData); ok && td != nil {
		return runTrigger{wftypes.TriggerKindHTTP, td}
	}
	if env.CronTrigger != nil {
		return runTrigger{wftypes.TriggerKindSchedule, env.CronTrigger}
	}
	if env.Record != nil {
		return runTrigger{wftypes.TriggerKindRecord, env.Record}
	}
	return runTrigger{}
}

// runEntity names the ERP record a run is about: the record of the event that
// started it, or the record a manual run was started from (the execute
// endpoint puts entityType/entityId into the run parameters). Both are empty
// for any other run. graph is the run's nodes: a generic record trigger
// (entity.status_changed) names its record type in its entityType input.
func runEntity(env nodes.Env, graph []wftypes.Node) (entityType, entityID string) {
	if env.ERPTrigger != nil {
		trigger := *env.ERPTrigger
		if trigger.EntityType == "" {
			trigger.EntityType = triggerEntityType(graph)
		}
		return erpTriggerEntity(trigger)
	}
	entityType, _ = env.Parameters["entityType"].(string)
	if entityType = strings.TrimSpace(entityType); entityType == "" {
		return "", ""
	}
	entityID, _ = env.Parameters["entityId"].(string)
	return entityType, strings.TrimSpace(entityID)
}

// triggerEntityType is the record type the graph's ERP-event trigger is
// limited to, or "" for any record (or no such trigger).
func triggerEntityType(graph []wftypes.Node) string {
	for _, node := range graph {
		if node.Type == triggers.ERPEventNodeType {
			return strings.TrimSpace(triggers.NodeInputValue(node, triggers.InputEntityType))
		}
	}
	return ""
}

// EventRecord names the record an ERP event is about, as a run of it is
// stored: see erpTriggerEntity.
func EventRecord(trigger nodes.ERPTriggerData) (entityType, entityID string) {
	return erpTriggerEntity(trigger)
}

// erpTriggerEntity names the record an ERP event is about: its record type is
// the one the event name tells (the rule the record pages list workflows by),
// else the one the trigger is limited to, else the type the payload names.
func erpTriggerEntity(trigger nodes.ERPTriggerData) (entityType, entityID string) {
	entityType = wftypes.EventEntityType(trigger.EventType)
	if entityType == "" {
		entityType = strings.TrimSpace(trigger.EntityType)
	}
	if entityType == "" {
		entityType, _ = trigger.Payload["entity_type"].(string)
		if entityType = strings.TrimSpace(entityType); entityType == "" {
			return "", ""
		}
	}
	return entityType, strings.TrimSpace(trigger.EntityID)
}

// captureRunInput builds what is stored with a run so it can be replayed: its
// parameters and, encrypted with the company key, the trigger payload. Trigger
// payloads are third-party data (webhook bodies, messages, ERP records) that
// must replay byte for byte and may hold credentials, so they are sealed
// rather than scrubbed. A payload that cannot be sealed is left out: the run
// still executes but cannot be retried.
func (s *Service) captureRunInput(ctx context.Context, env nodes.Env, trigger runTrigger, startedBy, actingAs string) *wftypes.RunInput {
	input := &wftypes.RunInput{
		Parameters:  storedParameters(env.Parameters),
		TriggerKind: trigger.kind,
		StartedBy:   startedBy,
		ActingAs:    actingAs,
	}
	if trigger.kind == "" || s.cfg.TriggerVault == nil {
		return input
	}
	sealed, err := s.seal(trigger.payload, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "workflow.execution.trigger_snapshot_failed",
			logging.ErrorAttr(err),
			slog.String("trigger_kind", trigger.kind),
			slog.String(logging.FieldFailureLocation, "workflow.run.captureRunInput"),
		)
		return input
	}
	input.Trigger = sealed
	return input
}

func (s *Service) seal(payload any, companyID string) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode payload: %w", err)
	}
	sealed, err := s.cfg.TriggerVault.Encrypt(string(raw), companyID)
	if err != nil {
		return "", fmt.Errorf("seal payload: %w", err)
	}
	return sealed, nil
}

// replayEnv rebuilds the env a finished run started with, so a retry sees the
// same parameters and trigger payload instead of an empty trigger.
func (s *Service) replayEnv(ctx context.Context, original *wftypes.WorkflowExecution) (nodes.Env, error) {
	env := s.cfg.EnvForContext(ctx)
	env.TestRun = original.Mode == wftypes.ExecutionModeTest
	input := original.Input
	if input == nil {
		return env, nil
	}
	env.Parameters = mergeParameters(env.Parameters, input.Parameters)
	kept := input.Trigger != "" && s.cfg.TriggerVault != nil
	if input.TriggerKind == "" || input.TriggerKind == wftypes.TriggerKindRecord && !kept {
		// The run knows which record it is about, and reads it as it is now.
		readRunRecord(ctx, &env)
		return env, nil
	}
	if !kept {
		return env, apperr.Conflict("this run's trigger payload was not recorded, so it cannot be replayed")
	}
	raw, err := s.cfg.TriggerVault.Decrypt(input.Trigger, original.CompanyID)
	if err != nil {
		return env, fmt.Errorf("open trigger payload of execution %s: %w", original.ID, err)
	}
	if err := restoreTrigger(&env, input.TriggerKind, []byte(raw)); err != nil {
		return env, fmt.Errorf("decode trigger payload of execution %s: %w", original.ID, err)
	}
	return env, nil
}

// restoreTrigger decodes a stored trigger payload back onto the env field its
// trigger node reads.
func restoreTrigger(env *nodes.Env, kind string, raw []byte) error {
	switch kind {
	case wftypes.TriggerKindERPEvent:
		var td nodes.ERPTriggerData
		if err := json.Unmarshal(raw, &td); err != nil {
			return err
		}
		env.ERPTrigger = &td
	case wftypes.TriggerKindHTTP:
		var td wfhttp.HTTPTriggerData
		if err := json.Unmarshal(raw, &td); err != nil {
			return err
		}
		env.HTTPTrigger = &td
	case wftypes.TriggerKindSchedule:
		var td nodes.CronTriggerData
		if err := json.Unmarshal(raw, &td); err != nil {
			return err
		}
		env.CronTrigger = &td
	case wftypes.TriggerKindRecord:
		return json.Unmarshal(raw, &env.Record)
	default:
		return fmt.Errorf("unknown trigger kind %q", kind)
	}
	return nil
}

// storedParameters is the copy of a run's parameters kept for replay: the
// reserved idempotency key selects the execution id and is not a parameter.
func storedParameters(params map[string]any) map[string]any {
	stored := maps.Clone(params)
	delete(stored, idempotencyParam)
	if len(stored) == 0 {
		return nil
	}
	return stored
}

// mergeParameters lays run parameters over the env's own (plugin context
// variables) without mutating either map.
func mergeParameters(base, params map[string]any) map[string]any {
	if len(params) == 0 {
		return base
	}
	merged := make(map[string]any, len(base)+len(params))
	maps.Copy(merged, base)
	maps.Copy(merged, params)
	return merged
}

// exposeRunInput fills the client-safe view of a run's input: how it started,
// who it acts as and its parameters with credentials redacted. The sealed
// trigger payload is never exposed.
func exposeRunInput(e *wftypes.WorkflowExecution) {
	if e == nil || e.Input == nil {
		return
	}
	e.TriggerKind = e.Input.TriggerKind
	e.Parameters = redact.Map(e.Input.Parameters)
	e.StartedBy = e.Input.StartedBy
	e.ActingAs = e.Input.ActingAs
}
