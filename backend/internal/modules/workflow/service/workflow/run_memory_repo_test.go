package workflowsvc

import (
	"context"
	"slices"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The execution half of memoryRepo mirrors the SQL contract of
// repository.WorkflowStore: what is fixed at create, what a final update may
// change, and how a reservation is claimed, reclaimed and released. Like the
// database, it stamps UpdatedAt (the heartbeat column) with its own clock and
// measures silence against that clock.

func runningStatus(status string) bool {
	return status == wftypes.StatusSubmitted || status == wftypes.StatusExecuting
}

func (m *memoryRepo) ListExecutions(_ context.Context, f wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	page := wftypes.ExecutionPage{Executions: []wftypes.WorkflowExecution{}}
	for _, e := range m.executions {
		switch {
		case f.WorkflowID != "" && e.WorkflowID != f.WorkflowID,
			f.Status != "" && e.Status != f.Status,
			f.Mode != "" && e.Mode != f.Mode,
			f.Mode == "" && !f.IncludeTest && e.Mode == wftypes.ExecutionModeTest:
			continue
		}
		page.Executions = append(page.Executions, *e)
	}
	slices.SortFunc(page.Executions, func(a, b wftypes.WorkflowExecution) int { return b.CreatedAt.Compare(a.CreatedAt) })
	page.Total = len(page.Executions)
	return page, nil
}

func (m *memoryRepo) GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.executions[id]
	if !ok {
		return nil, errMemoryNotFound
	}
	// Company-scoped, matching production GetExecution's WHERE clause: a row
	// that belongs to a different company must not be visible to this caller.
	scope := tenant.FromContext(ctx)
	if scope.CompanyID != "" && e.CompanyID != "" && e.CompanyID != scope.CompanyID {
		return nil, errMemoryNotFound
	}
	cp := *e
	return &cp, nil
}

func (m *memoryRepo) GetReservedExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	return m.GetExecution(ctx, id)
}

func (m *memoryRepo) CreateExecution(_ context.Context, e *wftypes.WorkflowExecution) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.executions[e.ID]; exists {
		return wftypes.ErrExecutionExists
	}
	for _, existing := range m.executions {
		// The dedup slot is scoped by company_id too, so two companies in the
		// same tenant using the same caller-supplied _idempotency_key do not
		// collide.
		if e.DeduplicationKey != "" && existing.TenantID == e.TenantID &&
			existing.CompanyID == e.CompanyID && existing.DeduplicationKey == e.DeduplicationKey {
			return wftypes.ErrExecutionExists
		}
	}
	cp := *e
	cp.UpdatedAt = time.Now()
	m.executions[e.ID] = &cp
	return nil
}

func (m *memoryRepo) ReclaimExecution(_ context.Context, e *wftypes.WorkflowExecution, staleAfter time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.executions[e.ID]
	if !ok || existing.WorkflowID != e.WorkflowID || existing.TenantID != e.TenantID || existing.CompanyID != e.CompanyID {
		return false, nil
	}
	if existing.Input.Queued() {
		return false, nil
	}
	released := existing.DeduplicationKey == "" && existing.Status == wftypes.StatusError
	dead := existing.DeduplicationKey == e.DeduplicationKey && runningStatus(existing.Status) &&
		existing.UpdatedAt.Before(time.Now().Add(-staleAfter))
	if !released && !dead {
		return false, nil
	}
	cp := *e
	cp.CreatedAt = existing.CreatedAt
	cp.UpdatedAt = time.Now()
	m.executions[e.ID] = &cp
	return true, nil
}

func (m *memoryRepo) MarkExecutionRunning(_ context.Context, execID string, startedAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.executions[execID]
	if !ok || e.Status != wftypes.StatusSubmitted {
		return false, nil
	}
	e.Status = wftypes.StatusExecuting
	if e.StartedAt == nil {
		e.StartedAt = &startedAt
	}
	e.UpdatedAt = time.Now()
	return true, nil
}

func (m *memoryRepo) TouchExecution(_ context.Context, execID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.executions[execID]
	if !ok || !runningStatus(e.Status) {
		return false, nil
	}
	e.UpdatedAt = time.Now()
	m.touches++
	return true, nil
}

func (m *memoryRepo) SaveExecutionProgress(_ context.Context, execID string, nodeExecutions []wftypes.NodeExecution) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.executions[execID]
	if !ok || !runningStatus(e.Status) {
		return false, nil
	}
	e.NodeExecutions = slices.Clone(nodeExecutions)
	m.progressSaves++
	return true, nil
}

func (m *memoryRepo) UpdateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	return m.finishExecution(ctx, e, false)
}

func (m *memoryRepo) ReleaseExecution(ctx context.Context, e *wftypes.WorkflowExecution) error {
	return m.finishExecution(ctx, e, true)
}

func (m *memoryRepo) finishExecution(ctx context.Context, e *wftypes.WorkflowExecution, releaseKey bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.executions[e.ID]
	if !ok {
		return errMemoryNotFound
	}
	// A run finished from outside (cancel, reaper) keeps its status, error and
	// idempotency key.
	if runningStatus(existing.Status) {
		existing.Status = e.Status
		existing.Error = e.Error
		existing.EndedAt = e.EndedAt
		if releaseKey {
			existing.DeduplicationKey = ""
		}
	} else if existing.EndedAt == nil {
		existing.EndedAt = e.EndedAt
	}
	existing.Usage = e.Usage
	existing.NodeExecutions = e.NodeExecutions
	if existing.StartedAt == nil {
		existing.StartedAt = e.StartedAt
	}
	if e.RuntimeVersion != "" {
		existing.RuntimeVersion = e.RuntimeVersion
	}
	if e.Definition != nil {
		existing.Definition = e.Definition
	}
	existing.UpdatedAt = time.Now()
	// The caller is handed the outcome the row holds, like RETURNING does.
	e.Status, e.Error, e.DeduplicationKey = existing.Status, existing.Error, existing.DeduplicationKey
	e.StartedAt, e.EndedAt = existing.StartedAt, existing.EndedAt
	return nil
}

func (m *memoryRepo) FailStaleExecutions(_ context.Context, silentFor, overrunAfter time.Duration, limit int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	silentSince, startedBefore := now.Add(-silentFor), now.Add(-overrunAfter)
	failed := 0
	for _, e := range m.executions {
		if failed == limit || !runningStatus(e.Status) || e.Input.Queued() {
			continue
		}
		started := e.CreatedAt
		if e.StartedAt != nil {
			started = *e.StartedAt
		}
		switch {
		case e.UpdatedAt.Before(silentSince):
			e.Error = wftypes.ErrorRunInterrupted
		case started.Before(startedBefore):
			e.Error = wftypes.ErrorRunOverran
		default:
			continue
		}
		e.Status = wftypes.StatusError
		e.DeduplicationKey = ""
		lastSeen := e.UpdatedAt
		e.EndedAt = &lastSeen
		failed++
	}
	return failed, nil
}

// ClaimEventTriggerExecution takes the oldest submitted row of the ERP event
// trigger queue from the tenant with the fewest runs executing, passing over
// tenants at maxPerTenant, the way WorkflowStore does.
func (m *memoryRepo) ClaimEventTriggerExecution(_ context.Context, maxPerTenant int) (*wftypes.WorkflowExecution, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	executing := map[string]int{}
	for _, e := range m.executions {
		if e.Status == wftypes.StatusExecuting {
			executing[e.TenantID]++
		}
	}
	var next *wftypes.WorkflowExecution
	for _, e := range m.executions {
		if e.Status != wftypes.StatusSubmitted || !e.Input.Queued() || executing[e.TenantID] >= maxPerTenant {
			continue
		}
		if next == nil || executing[e.TenantID] < executing[next.TenantID] ||
			(executing[e.TenantID] == executing[next.TenantID] && e.CreatedAt.Before(next.CreatedAt)) {
			next = e
		}
	}
	if next == nil {
		return nil, nil
	}
	now := time.Now()
	next.Status = wftypes.StatusExecuting
	if next.StartedAt == nil {
		next.StartedAt = &now
	}
	next.UpdatedAt = now
	cp := *next
	return &cp, nil
}

func (m *memoryRepo) CountExecutingRuns(_ context.Context, tenantID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, e := range m.executions {
		if e.TenantID == tenantID && e.Status == wftypes.StatusExecuting {
			n++
		}
	}
	return n, nil
}

func (m *memoryRepo) MarkInterruptedEventTriggers(_ context.Context, staleBefore time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var changed int64
	for _, e := range m.executions {
		if e.Status == wftypes.StatusExecuting && e.Input.Queued() && e.UpdatedAt.Before(staleBefore) {
			now := time.Now()
			e.Status = wftypes.StatusError
			e.Error = "event trigger execution was interrupted; review side effects before retrying"
			e.EndedAt = &now
			e.UpdatedAt = now
			changed++
		}
	}
	return changed, nil
}

// cancelExecution flips a running execution to cancelled the way
// WorkflowStore.CancelExecution does, without touching the in-process cancel
// registry: it is how another replica (or the API) cancels a run.
func (m *memoryRepo) cancelExecution(execID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.executions[execID]
	if !ok || !runningStatus(e.Status) {
		return false
	}
	now := time.Now()
	e.Status = wftypes.StatusCancelled
	e.EndedAt = &now
	e.UpdatedAt = now
	return true
}

// stored returns a copy of the persisted execution, or nil.
func (m *memoryRepo) stored(execID string) *wftypes.WorkflowExecution {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.executions[execID]
	if !ok {
		return nil
	}
	cp := *e
	return &cp
}

// onlyExecution returns a copy of the single persisted execution.
func (m *memoryRepo) onlyExecution() *wftypes.WorkflowExecution {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.executions) != 1 {
		return nil
	}
	for _, e := range m.executions {
		cp := *e
		return &cp
	}
	return nil
}
