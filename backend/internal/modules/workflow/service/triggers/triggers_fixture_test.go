package triggers

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// fixedTriggers serves a scope's triggers from memory and counts the reads.
type fixedTriggers struct {
	mu           sync.Mutex
	triggers     []EventTrigger
	version      string
	names        TriggerNames
	skipped      []skippedTrigger
	listCalls    atomic.Int32
	versionCalls atomic.Int32
}

func triggersOn(event events.Type, workflowIDs ...string) *fixedTriggers {
	f := &fixedTriggers{version: "v1"}
	for _, id := range workflowIDs {
		f.triggers = append(f.triggers, EventTrigger{WorkflowID: id, EventName: string(event)})
	}
	return f
}

func (f *fixedTriggers) ListEventTriggers(context.Context) ([]EventTrigger, error) {
	f.listCalls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]EventTrigger(nil), f.triggers...), nil
}

func (f *fixedTriggers) WorkflowsVersion(context.Context) (string, error) {
	f.versionCalls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.version, nil
}

func (f *fixedTriggers) TriggerNames(context.Context, string) (TriggerNames, error) {
	return f.names, nil
}

// skippedTrigger is one skipped run a listener asked to store.
type skippedTrigger struct {
	workflowID string
	trigger    nodes.ERPTriggerData
	dedupKey   string
	reason     string
}

func (f *fixedTriggers) RecordSkippedERPTrigger(_ context.Context, workflowID string, trigger nodes.ERPTriggerData, deduplicationKey, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.skipped = append(f.skipped, skippedTrigger{workflowID, trigger, deduplicationKey, reason})
	return nil
}

func (f *fixedTriggers) skippedRuns() []skippedTrigger {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]skippedTrigger(nil), f.skipped...)
}

// replace swaps the triggers and bumps the version, as a save on another
// server would.
func (f *fixedTriggers) replace(version string, triggers ...EventTrigger) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.triggers, f.version = triggers, version
}
