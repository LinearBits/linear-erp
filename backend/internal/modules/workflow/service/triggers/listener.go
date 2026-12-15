package triggers

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// versionCheckInterval is how often a scope's trigger index asks whether any
// of its workflows changed (WorkflowsVersion). A save on this server drops
// the index at once (InvalidateCache); one on another server is seen within
// this interval.
const versionCheckInterval = time.Second

// triggerIndex is a scope's enabled ERP-event triggers keyed by event name.
type triggerIndex struct {
	byEvent   map[string][]EventTrigger
	version   string
	checkedAt time.Time
}

type triggerIndexKey struct {
	tenantID  string
	companyID string
}

func newTriggerIndex(triggers []EventTrigger, version string) *triggerIndex {
	idx := &triggerIndex{byEvent: make(map[string][]EventTrigger), version: version, checkedAt: time.Now()}
	for _, t := range triggers {
		idx.byEvent[t.EventName] = append(idx.byEvent[t.EventName], t)
	}
	return idx
}

// match returns the triggers that start a workflow for event, one per workflow.
func (idx *triggerIndex) match(event events.Event) []EventTrigger {
	var out []EventTrigger
	seen := map[string]bool{}
	for _, key := range EventKeys(event) {
		for _, t := range idx.byEvent[key] {
			if seen[t.WorkflowID] || !t.Accepts(event) {
				continue
			}
			seen[t.WorkflowID] = true
			out = append(out, t)
		}
	}
	return out
}

// EventListener subscribes to domain events and queues matching workflows.
type EventListener struct {
	svc      EventTriggerService
	eventBus *events.Bus

	// pluginEnabled gates event dispatch: when nil, delivery fails for outbox retry.
	// When set, events for tenants where the "workflow" plugin is disabled are dropped.
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)

	mu         sync.Mutex
	cache      map[triggerIndexKey]*triggerIndex
	generation uint64
	sfg        singleflight.Group

	stop      chan struct{}
	runCtx    context.Context
	runCancel context.CancelFunc

	// subscription is the bus handle for the wildcard registration; Stop uses it
	// so exactly this listener's handler is removed (handler-identity matching
	// cannot distinguish method values of different receivers).
	subscription *events.Subscription
}

// maxWorkflowEventDepth caps chains of event-triggered workflow runs (a run's
// writes triggering further runs), so a workflow that reacts to the events it
// causes, or two workflows that feed each other, cannot loop forever.
const maxWorkflowEventDepth = 3

// WithPluginEnabled configures the PluginEnabled gate. When fn is non-nil,
// events for tenants where the "workflow" plugin is not enabled are skipped
// before any workflow lookups occur.
func (el *EventListener) WithPluginEnabled(fn func(ctx context.Context, tenantID, pluginID string) (bool, error)) *EventListener {
	el.pluginEnabled = fn
	return el
}

// NewEventListener wires the ERP domain event bus to workflow execution.
func NewEventListener(svc EventTriggerService, eventBus *events.Bus) *EventListener {
	// Initialize runCtx so cachedWorkflows is safe before Start is invoked.
	ctx, cancel := context.WithCancel(logging.RootContext("workflow", "event_listener"))
	return &EventListener{
		svc:       svc,
		eventBus:  eventBus,
		cache:     make(map[triggerIndexKey]*triggerIndex),
		stop:      make(chan struct{}),
		runCtx:    ctx,
		runCancel: cancel,
	}
}

// InvalidateCache drops the trigger index of a tenant/company (or every index
// when both IDs are empty). Workflow saves call it so this server sees the
// new triggers at once; other servers see them on their next version check.
func (el *EventListener) InvalidateCache(tenantID, companyID string) {
	el.mu.Lock()
	defer el.mu.Unlock()
	el.generation++
	if tenantID == "" && companyID == "" {
		el.cache = make(map[triggerIndexKey]*triggerIndex)
		return
	}
	delete(el.cache, triggerIndexKey{tenantID: tenantID, companyID: companyID})
	if companyID != "" {
		delete(el.cache, triggerIndexKey{tenantID: tenantID, companyID: ""})
	}
}

// matchingTriggers returns the enabled triggers of the event's scope that
// start a workflow for it.
func (el *EventListener) matchingTriggers(ctx context.Context, event events.Event) ([]EventTrigger, error) {
	idx, err := el.triggerIndex(ctx, event.TenantID, event.CompanyID)
	if err != nil {
		return nil, err
	}
	return idx.match(event), nil
}

// triggerIndex returns the scope's trigger index: the cached one while it was
// checked within versionCheckInterval or its version still holds, else a
// fresh read. Concurrent misses of a scope share one read.
func (el *EventListener) triggerIndex(ctx context.Context, tenantID, companyID string) (*triggerIndex, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := triggerIndexKey{tenantID: tenantID, companyID: companyID}
	el.mu.Lock()
	cached := el.cache[key]
	el.mu.Unlock()
	if cached != nil && time.Since(cached.checkedAt) < versionCheckInterval {
		return cached, nil
	}
	// The long-lived listener context runs the reads: a short-lived event
	// context must not fail the read the other waiters share.
	readCtx := tenant.WithScope(el.runCtx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	v, err, _ := el.sfg.Do(tenantID+"|"+companyID, func() (any, error) {
		el.mu.Lock()
		current, generation := el.cache[key], el.generation
		el.mu.Unlock()
		if current != nil && time.Since(current.checkedAt) < versionCheckInterval {
			return current, nil
		}
		version, err := el.svc.WorkflowsVersion(readCtx)
		if err != nil {
			return nil, err
		}
		var idx *triggerIndex
		if current != nil && current.version == version {
			idx = &triggerIndex{byEvent: current.byEvent, version: version, checkedAt: time.Now()}
		} else {
			triggers, err := el.svc.ListEventTriggers(readCtx)
			if err != nil {
				return nil, err
			}
			idx = newTriggerIndex(triggers, version)
		}
		el.mu.Lock()
		// An invalidation during the read leaves the cache empty: the next
		// event reads again rather than keeping what the save replaced.
		if el.generation == generation {
			el.cache[key] = idx
		}
		el.mu.Unlock()
		return idx, nil
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "workflow.event_listener.trigger_index_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.EventListener.triggerIndex"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return nil, fmt.Errorf("read workflow event triggers: %w", err)
	}
	return v.(*triggerIndex), nil
}

// Start subscribes to the domain event bus.
func (el *EventListener) Start(ctx context.Context) {
	if el.eventBus == nil || el.svc == nil {
		logging.InfraEvent(ctx, slog.LevelError, "workflow.event_listener.start_failed",
			slog.String(logging.FieldFailureLocation, "workflow.EventListener.Start"),
			slog.String(logging.FieldFailureReason, "missing_dependencies"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
		return
	}
	el.runCtx, el.runCancel = context.WithCancel(logging.WithOperation(ctx, "workflow", "event_listener"))
	logging.InfraEvent(el.runCtx, slog.LevelInfo, "workflow.event_listener.starting",
		slog.String(logging.FieldFailureLocation, "workflow.EventListener.Start"),
	)
	el.subscription = el.eventBus.Subscribe("*", "workflow.event_triggers", el.handleEvent)
}
