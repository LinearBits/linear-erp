package crud

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/cache"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// hookTxManager runs commit hooks after fn, as the postgres TxManager does,
// and calls beforeCommit in between: what a concurrent request could observe
// while the transaction is still open.
type hookTxManager struct {
	beforeCommit func()
}

func (m hookTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	txCtx, hooks := db.ContextWithCommitHooks(ctx)
	if err := fn(txCtx, nil); err != nil {
		return err
	}
	if m.beforeCommit != nil {
		m.beforeCommit()
	}
	hooks.Run()
	return nil
}

func (m hookTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

func newListCacheRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return mr, rdb
}

func TestDelete_InvalidatesListCacheAfterCommit(t *testing.T) {
	mr, rdb := newListCacheRedis(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	versionKey := cache.EntityListVersionKey("t1", "c1", "Category")
	brandKey := cache.EntityListVersionKey("t1", "c1", "Brand")

	versionAt := func() string {
		v, _ := mr.Get(versionKey)
		return v
	}
	var atCommit string
	txMgr := hookTxManager{beforeCommit: func() { atCommit = versionAt() }}
	repo := &cacheStubRepo{data: map[string]map[string]map[string]any{
		"Category": {"t1:cat1": {"id": "cat1", "name": "Mugs"}},
	}}
	cs := NewCompositeService(EntityConfig{EntityName: "Category", Invalidates: []string{"Brand"}},
		repo, nil, rdb, testutil.BusOutbox{}, txMgr)

	if err := cs.Delete(ctx, "cat1"); err != nil {
		t.Fatal(err)
	}
	if atCommit != "" {
		t.Fatalf("list cache was invalidated before the delete committed (version %q)", atCommit)
	}
	if got := versionAt(); got != "1" {
		t.Fatalf("list cache version after delete = %q, want 1", got)
	}
	if got, _ := mr.Get(brandKey); got != "1" {
		t.Fatalf("invalidated entity's list cache version = %q, want 1", got)
	}
}

func TestDelete_InvalidatesListCacheWithoutCommitHooks(t *testing.T) {
	mr, rdb := newListCacheRedis(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	repo := &cacheStubRepo{data: map[string]map[string]map[string]any{
		"Brand": {"t1:b1": {"id": "b1", "name": "Acme"}},
	}}
	cs := NewCompositeService(EntityConfig{EntityName: "Brand"}, repo, nil, rdb, testutil.BusOutbox{}, testutil.NoOpTxManager{})

	if err := cs.Delete(ctx, "b1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := mr.Get(cache.EntityListVersionKey("t1", "c1", "Brand")); got != "1" {
		t.Fatalf("list cache version after delete = %q, want 1", got)
	}
}

func TestRoleWrites_PublishRBACInvalidationAfterCommit(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	var published int
	stop := platformauth.AddRBACInvalidationListener(func(context.Context, string) { published++ })
	t.Cleanup(stop)

	var atCommit int
	txMgr := hookTxManager{beforeCommit: func() { atCommit = published }}
	newService := func(entity string, repo *stubCRUDRepo) *CompositeService {
		bus := events.NewBus()
		return NewCompositeService(EntityConfig{EntityName: entity}, repo, bus, nil, testutil.BusOutbox{Bus: bus}, txMgr)
	}

	cases := []struct {
		name  string
		write func(cs *CompositeService) error
		svc   *CompositeService
	}{
		{
			name: "role assignment changed",
			svc: newService("UserRole", &stubCRUDRepo{created: map[string]map[string]any{
				"UserRole": {"id": "ur1", "role_type": "manager", "is_active": true},
			}}),
			write: func(cs *CompositeService) error {
				_, err := cs.Update(ctx, "ur1", map[string]any{"role_type": "cashier"})
				return err
			},
		},
		{
			name: "role assignment granted",
			svc:  newService("UserRole", &stubCRUDRepo{created: map[string]map[string]any{}}),
			write: func(cs *CompositeService) error {
				_, err := cs.Create(ctx, map[string]any{"id": "ur2", "role_type": "manager"})
				return err
			},
		},
		{
			name: "role deleted",
			svc: newService("Role", &stubCRUDRepo{created: map[string]map[string]any{
				"Role": {"id": "r1", "name": "Shift lead"},
			}}),
			write: func(cs *CompositeService) error { return cs.Delete(ctx, "r1") },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			published, atCommit = 0, -1
			if err := tc.write(tc.svc); err != nil {
				t.Fatal(err)
			}
			if atCommit != 0 {
				t.Fatalf("RBAC caches were invalidated %d time(s) before the write committed", atCommit)
			}
			if published == 0 {
				t.Fatal("RBAC caches were not invalidated after the write committed")
			}
		})
	}
}
