package workflowsvc

import (
	"context"
	"sync"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// memoryRepo is an in-memory workflowsvc.Repository for service-layer tests.
type memoryRepo struct {
	mu sync.Mutex

	workflows  map[string]*wftypes.Workflow
	executions map[string]*wftypes.WorkflowExecution
	touches    int
	secrets    map[string]*Secret
	secretMap  map[string]string
	triggers   map[string]*WorkflowTriggerRow

	// progressSaves counts the step-by-step writes of running executions.
	progressSaves int
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{
		workflows:  make(map[string]*wftypes.Workflow),
		executions: make(map[string]*wftypes.WorkflowExecution),
		secrets:    make(map[string]*Secret),
		secretMap:  make(map[string]string),
		triggers:   make(map[string]*WorkflowTriggerRow),
	}
}

func (m *memoryRepo) SecretMap(_ context.Context, _ Crypto) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]string, len(m.secretMap))
	for k, v := range m.secretMap {
		out[k] = v
	}
	return out, nil
}

func (m *memoryRepo) CountWorkflows(_ context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.workflows), nil
}

func (m *memoryRepo) ListWorkflows(_ context.Context, _, _ int) ([]wftypes.Workflow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]wftypes.Workflow, 0, len(m.workflows))
	for _, w := range m.workflows {
		out = append(out, *w)
	}
	return out, nil
}

func (m *memoryRepo) ListAllWorkflowsForTriggerSync(_ context.Context, _, _ int) ([]wftypes.Workflow, error) {
	return m.ListWorkflows(context.Background(), 0, 0)
}

func (m *memoryRepo) GetWorkflow(_ context.Context, id string) (*wftypes.Workflow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.workflows[id]
	if !ok {
		return nil, errMemoryNotFound
	}
	cp := *w
	return &cp, nil
}

func (m *memoryRepo) GetWorkflowCompanyID(_ context.Context, id, tenantID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.workflows[id]
	if !ok || (tenantID != "" && w.TenantID != tenantID) {
		return "", errMemoryNotFound
	}
	return w.CompanyID, nil
}

func (m *memoryRepo) CreateWorkflow(_ context.Context, w *wftypes.Workflow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *w
	m.workflows[w.ID] = &cp
	return nil
}

func (m *memoryRepo) UpdateWorkflow(_ context.Context, w *wftypes.Workflow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *w
	m.workflows[w.ID] = &cp
	return nil
}

func (m *memoryRepo) SetEnabled(_ context.Context, id string, enabled bool, expected *time.Time) (time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.workflows[id]
	if !ok {
		return time.Time{}, errMemoryNotFound
	}
	if expected != nil && !w.UpdatedAt.Equal(*expected) {
		return time.Time{}, apperr.Conflict("workflow was updated by another session")
	}
	w.Enabled = enabled
	w.UpdatedAt = time.Now().UTC()
	return w.UpdatedAt, nil
}

func (m *memoryRepo) SetFirstPublished(_ context.Context, id, revisionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.workflows[id]
	if !ok {
		return errMemoryNotFound
	}
	w.PublishedRevisionID = revisionID
	return nil
}

func (m *memoryRepo) DeleteWorkflow(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.workflows, id)
	return nil
}

func (m *memoryRepo) ListSecrets(_ context.Context) ([]Secret, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Secret, 0, len(m.secrets))
	for _, s := range m.secrets {
		out = append(out, *s)
	}
	return out, nil
}

func (m *memoryRepo) GetSecret(_ context.Context, id string) (*Secret, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.secrets[id]
	if !ok {
		return nil, errMemoryNotFound
	}
	cp := *s
	return &cp, nil
}

func (m *memoryRepo) CreateSecret(_ context.Context, sec *Secret, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *sec
	m.secrets[sec.ID] = &cp
	return nil
}

func (m *memoryRepo) UpdateSecret(_ context.Context, id, name, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.secrets[id]
	if !ok {
		return errMemoryNotFound
	}
	s.Name = name
	s.UpdatedAt = time.Now()
	return nil
}

func (m *memoryRepo) DeleteSecret(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.secrets, id)
	return nil
}

func (m *memoryRepo) GetEndpointTrigger(_ context.Context, workflowID string) (*WorkflowTriggerRow, error) {
	return m.getTrigger("endpoint:" + workflowID)
}

func (m *memoryRepo) getTrigger(key string) (*WorkflowTriggerRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.triggers[key]
	if !ok {
		return nil, errMemoryNotFound
	}
	cp := *row
	return &cp, nil
}

type memoryNotFound struct{}

func (memoryNotFound) Error() string { return "not found" }

var errMemoryNotFound = memoryNotFound{}

type stubCrypto struct{}

func (stubCrypto) Encrypt(plaintext, _ string) (string, error) { return "enc:" + plaintext, nil }

func newExtendedTestService(t *testing.T) (*Service, *memoryRepo) {
	t.Helper()
	repo := newMemoryRepo()
	svc := New(Config{
		Repo:     repo,
		Crypto:   stubCrypto{},
		NotFound: errMemoryNotFound,
	})
	return svc, repo
}
