package execution

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
)

// taskStore creates tasks, refusing the one titled "bad" (or every create
// while down is set), and counts what it created.
type taskStore struct {
	mu      sync.Mutex
	created []string
	down    bool
}

func (s *taskStore) Create(_ context.Context, _ string, data map[string]any) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	title, _ := data["title"].(string)
	if s.down || title == "bad" {
		return nil, errors.New("database unavailable")
	}
	s.created = append(s.created, title)
	return map[string]any{"id": title, "title": title}, nil
}

func (s *taskStore) Update(context.Context, string, string, map[string]any) (map[string]any, error) {
	return nil, errors.New("not used")
}

func (s *taskStore) Get(context.Context, string, string) (map[string]any, error) {
	return nil, errors.New("not used")
}

func (s *taskStore) List(context.Context, string, map[string]any, int, int) ([]map[string]any, int, error) {
	return nil, 0, nil
}

func (s *taskStore) Delete(context.Context, string, string) error { return errors.New("not used") }

// A once-per-item create step with a retry setting used to create again every
// record whose item had gone through when another item failed: each retry
// re-ran the whole step, so the run left duplicate records behind.
func TestRetriesNeverRecreateRecordsOfAPerItemERPWrite(t *testing.T) {
	store := &taskStore{}
	items := []any{map[string]any{"name": "a"}, map[string]any{"name": "bad"}, map[string]any{"name": "c"}}
	wf := &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{{
		ID: "create", Type: "erp-create-entity",
		Inputs: []wftypes.Parameter{
			input("items", items),
			input("entityType", "Task"),
			input("data", map[string]any{"title": "{{item.name}}"}),
		},
		Metadata: map[string]string{"executePerItem": "true", "retries": "3", "retryWaitMs": "1"},
	}}}
	exec, byID := mustExecute(t, NewExecutor(nodes.Default, nodes.Env{CRUD: store}), context.Background(), wf)
	if exec.Status != wftypes.StatusError || byID["create"].Attempt != 1 {
		t.Fatalf("status=%s attempt=%d, want one failed attempt", exec.Status, byID["create"].Attempt)
	}
	if len(store.created) != 2 {
		t.Fatalf("created %v, want each good item once", store.created)
	}
}

// A single create the ERP refused wrote nothing, so the step's retry setting
// still tries it again.
func TestRetriesRepeatAnERPWriteThatWroteNothing(t *testing.T) {
	store := &taskStore{down: true}
	wf := &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{{
		ID: "create", Type: "erp-create-entity",
		Inputs: []wftypes.Parameter{
			input("entityType", "Task"),
			input("data", map[string]any{"title": "a"}),
		},
		Metadata: map[string]string{"retries": "2", "retryWaitMs": "1"},
	}}}
	exec, byID := mustExecute(t, NewExecutor(nodes.Default, nodes.Env{CRUD: store}), context.Background(), wf)
	if exec.Status != wftypes.StatusError || byID["create"].Attempt != 3 {
		t.Fatalf("status=%s attempt=%d, want three attempts", exec.Status, byID["create"].Attempt)
	}
}

// Every node that writes to the ERP declares it, so the executor never
// repeats a write that may have gone through.
func TestERPWriteNodesDeclareSideEffects(t *testing.T) {
	for _, id := range []string{"erp-create-entity", "erp-update-entity", "erp-delete-entity", "erp-create-task", "erp-record-action", "erp-send-notification"} {
		nt, ok := nodes.Default.Lookup(id)
		if !ok || !nt.SideEffects {
			t.Errorf("%s: registered=%v sideEffects=%v", id, ok, nt.SideEffects)
		}
	}
}
