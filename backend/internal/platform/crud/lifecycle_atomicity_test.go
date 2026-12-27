package crud

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type lifecycleTxKey struct{}

type lifecycleRepo struct {
	stubCRUDRepo
	state map[string]any
	inTx  bool
}

func (r *lifecycleRepo) mutate(ctx context.Context, status string) (map[string]any, error) {
	r.inTx, _ = ctx.Value(lifecycleTxKey{}).(bool)
	r.state["status"] = status
	return maps.Clone(r.state), nil
}

func (r *lifecycleRepo) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	if r.state != nil {
		return maps.Clone(r.state), nil
	}
	return r.stubCRUDRepo.Get(ctx, entity, id)
}

func (r *lifecycleRepo) Archive(ctx context.Context, _, _, _ string) (map[string]any, error) {
	return r.mutate(ctx, "archived")
}

func (r *lifecycleRepo) Restore(ctx context.Context, _, _ string) (map[string]any, error) {
	return r.mutate(ctx, "active")
}

func (r *lifecycleRepo) Void(ctx context.Context, _, _, _ string) (map[string]any, error) {
	return r.mutate(ctx, "voided")
}

type lifecycleTxManager struct{ repo *lifecycleRepo }

func (m lifecycleTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	previous := maps.Clone(m.repo.state)
	err := fn(context.WithValue(ctx, lifecycleTxKey{}, true), nil)
	if err != nil {
		m.repo.state = previous
	}
	return err
}

func (m lifecycleTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

type lifecycleOutbox struct {
	events []events.Event
	err    error
	inTx   bool
}

func (o *lifecycleOutbox) Enqueue(ctx context.Context, event events.Event) error {
	o.inTx, _ = ctx.Value(lifecycleTxKey{}).(bool)
	o.events = append(o.events, event)
	return o.err
}

func TestLifecycleOutboxAtomicity(t *testing.T) {
	for _, action := range []string{"archive", "restore", "void"} {
		for _, fail := range []bool{false, true} {
			name := action + "/commit"
			if fail {
				name = action + "/rollback"
			}
			t.Run(name, func(t *testing.T) {
				repo := &lifecycleRepo{state: map[string]any{"id": "p1", "status": "original"}}
				outbox := &lifecycleOutbox{}
				if fail {
					outbox.err = errors.New("outbox unavailable")
				}
				svc := NewCRUDService(EntityConfig{EntityName: "Product", Archivable: true, Voidable: true}, repo, nil, nil, outbox, lifecycleTxManager{repo})
				var err error
				switch action {
				case "archive":
					_, err = svc.Archive(context.Background(), "p1")
				case "restore":
					_, err = svc.Restore(context.Background(), "p1")
				case "void":
					_, err = svc.Void(context.Background(), "p1")
				}
				if fail && (!errors.Is(err, outbox.err) || repo.state["status"] != "original") {
					t.Fatalf("mutation did not roll back: state=%v err=%v", repo.state, err)
				}
				if !fail && (err != nil || repo.state["status"] == "original") {
					t.Fatalf("mutation did not commit: state=%v err=%v", repo.state, err)
				}
				if !repo.inTx || !outbox.inTx {
					t.Fatal("repository and outbox must share the transaction context")
				}
			})
		}
	}
}

func TestRepeatedUpdatesHaveDistinctOutboxKeys(t *testing.T) {
	repo := &lifecycleRepo{stubCRUDRepo: stubCRUDRepo{created: map[string]map[string]any{"Product": {"id": "p1"}}}}
	outbox := &lifecycleOutbox{}
	svc := NewCRUDService(EntityConfig{EntityName: "Product", EventUpdated: events.ProductUpdated}, repo, nil, nil, outbox, lifecycleTxManager{repo})
	for _, name := range []string{"first", "second"} {
		if _, err := svc.Update(context.Background(), "p1", map[string]any{"name": name}); err != nil {
			t.Fatal(err)
		}
	}
	if len(outbox.events) != 2 {
		t.Fatalf("expected two events, got %d", len(outbox.events))
	}
	if outbox.events[0].DedupKey == "" || outbox.events[0].DedupKey == outbox.events[1].DedupKey {
		t.Fatal("distinct updates reuse a key and the outbox silently discards the second update")
	}
}

// Every CRUD service writes through the outbox inside a transaction, so both
// are required at construction.
func TestNewCRUDService_RequiresOutboxAndTxManager(t *testing.T) {
	for name, build := range map[string]func(){
		"no outbox": func() {
			NewCRUDService(EntityConfig{EntityName: "Product"}, &stubCRUDRepo{}, nil, nil, nil, testutil.NoOpTxManager{})
		},
		"no tx manager": func() {
			NewCRUDService(EntityConfig{EntityName: "Product"}, &stubCRUDRepo{}, nil, nil, &lifecycleOutbox{}, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("NewCRUDService accepted a missing dependency")
				}
			}()
			build()
		})
	}
}

// Archive, Restore and Void run the entity's AfterLifecycle hook in the
// transaction of the write, so a module can react to the transition (evict a
// cache) or refuse it (a warehouse that still holds stock).
func TestLifecycleRunsAfterLifecycleHook(t *testing.T) {
	refusal := errors.New("still in use")
	for _, action := range []string{LifecycleArchive, LifecycleRestore, LifecycleVoid} {
		for _, refuse := range []bool{false, true} {
			name := action + "/accepted"
			if refuse {
				name = action + "/refused"
			}
			t.Run(name, func(t *testing.T) {
				repo := &lifecycleRepo{state: map[string]any{"id": "w1", "status": "original"}}
				outbox := &lifecycleOutbox{}
				var gotAction, gotID string
				var gotRow map[string]any
				hookInTx := false
				svc := NewCRUDService(EntityConfig{
					EntityName: "Warehouse", Archivable: true, Voidable: true,
					AfterLifecycle: func(ctx context.Context, id, action string, row map[string]any) error {
						gotID, gotAction, gotRow = id, action, row
						hookInTx, _ = ctx.Value(lifecycleTxKey{}).(bool)
						if refuse {
							return refusal
						}
						return nil
					},
				}, repo, nil, nil, outbox, lifecycleTxManager{repo})
				var err error
				switch action {
				case LifecycleArchive:
					_, err = svc.Archive(context.Background(), "w1")
				case LifecycleRestore:
					_, err = svc.Restore(context.Background(), "w1")
				case LifecycleVoid:
					_, err = svc.Void(context.Background(), "w1")
				}
				if gotID != "w1" || gotAction != action || gotRow["status"] == "original" || !hookInTx {
					t.Fatalf("hook got id=%q action=%q row=%v inTx=%v", gotID, gotAction, gotRow, hookInTx)
				}
				if refuse {
					if !errors.Is(err, refusal) || repo.state["status"] != "original" || len(outbox.events) != 0 {
						t.Fatalf("a refused transition must roll back and publish nothing: state=%v events=%d err=%v", repo.state, len(outbox.events), err)
					}
					return
				}
				if err != nil || repo.state["status"] == "original" || len(outbox.events) != 1 {
					t.Fatalf("transition did not commit: state=%v events=%d err=%v", repo.state, len(outbox.events), err)
				}
			})
		}
	}
}
