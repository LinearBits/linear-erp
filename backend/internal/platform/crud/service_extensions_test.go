package crud

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// commitLogTx runs commit hooks like the real manager and records the commit.
type commitLogTx struct {
	testutil.NoOpTxManager
	log *[]string
}

func (m commitLogTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	ctx, hooks := db.ContextWithCommitHooks(ctx)
	if err := fn(ctx, nil); err != nil {
		return err
	}
	*m.log = append(*m.log, "commit")
	hooks.Run()
	return nil
}

func TestEveryRecordWriteRunsTheExtensions(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	var log []string
	refuse := false
	registry := extensions.NewRegistry(func(context.Context, string, string) (bool, error) { return true, nil })
	hook := func(point extensions.Point) extensions.Hook {
		return extensions.Hook{
			Declaration: extensions.Declaration{Entity: "product", Point: point},
			Run: func(_ context.Context, w extensions.Write) error {
				log = append(log, fmt.Sprintf("%s %s %s %v", point, w.Operation, w.ID, w.Values["name"]))
				if refuse {
					return apperr.Conflict("no")
				}
				return nil
			},
		}
	}
	declared := []extensions.Declaration{{Entity: "product", Point: extensions.Before}, {Entity: "product", Point: extensions.After}}
	if err := registry.Register("warranty", declared, []extensions.Hook{hook(extensions.Before), hook(extensions.After)}); err != nil {
		t.Fatal(err)
	}
	repo := &stubCRUDRepo{created: map[string]map[string]any{}}
	service := NewCRUDService(EntityConfig{EntityName: "Product", Archivable: true, Voidable: true},
		repo, events.NewBus(), nil, testutil.BusOutbox{Bus: events.NewBus()}, commitLogTx{log: &log}).WithExtensions(registry)

	writes := []struct {
		name string
		run  func() error
		want string
	}{
		{"create", func() error {
			_, err := service.Create(ctx, map[string]any{"id": "p1", "name": "Lamp"})
			return err
		}, "create p1 Lamp"},
		{"update", func() error {
			_, err := service.Update(ctx, "p1", map[string]any{"name": "Desk lamp"})
			return err
		}, "update p1 Desk lamp"},
		{"archive", func() error { _, err := service.Archive(ctx, "p1"); return err }, "archive p1 <nil>"},
		{"restore", func() error { _, err := service.Restore(ctx, "p1"); return err }, "restore p1 <nil>"},
		{"void", func() error { _, err := service.Void(ctx, "p1"); return err }, "void p1 <nil>"},
		{"delete", func() error { return service.Delete(ctx, "p1") }, "delete p1 <nil>"},
	}
	for _, w := range writes {
		t.Run(w.name, func(t *testing.T) {
			log, refuse = nil, false
			if err := w.run(); err != nil {
				t.Fatal(err)
			}
			if want := []string{"before " + w.want, "commit", "after " + w.want}; !slices.Equal(log, want) {
				t.Fatalf("ran %q, want %q", log, want)
			}

			log, refuse = nil, true
			if err := w.run(); !apperr.IsConflict(err) {
				t.Fatalf("err = %v, want the refusal", err)
			}
			if want := []string{"before " + w.want}; !slices.Equal(log, want) {
				t.Fatalf("a refused write ran %q", log)
			}
		})
	}
}
