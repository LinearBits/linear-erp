package crud

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type updateReadFailureRepo struct {
	*stubCRUDRepo
	readErr error
	wrote   bool
}

func (r *updateReadFailureRepo) Get(context.Context, string, string) (map[string]any, error) {
	return nil, r.readErr
}

func (r *updateReadFailureRepo) Update(context.Context, string, string, map[string]any) (map[string]any, error) {
	r.wrote = true
	return map[string]any{"id": "p1"}, nil
}

func TestUpdate_RequiresStoredRowForValidationAndHooks(t *testing.T) {
	readErr := errors.New("stored row unavailable")
	for name, cfg := range map[string]EntityConfig{
		"validator": {Validators: []Validator{CustomValidator{Fn: func(context.Context, map[string]any) error { return nil }}}},
		"hook": {BeforeUpdate: func(context.Context, string, map[string]any) error {
			t.Fatal("update hook ran without the stored row")
			return nil
		}},
		"revision":     {EnableRevision: true},
		"status event": {StatusEvents: map[string]events.Type{"active": "Product:activated"}},
	} {
		for _, unavailable := range []bool{true, false} {
			t.Run(name+"/"+map[bool]string{true: "read failure", false: "missing row"}[unavailable], func(t *testing.T) {
				repo := &updateReadFailureRepo{stubCRUDRepo: &stubCRUDRepo{}}
				if unavailable {
					repo.readErr = readErr
				}
				cfg.EntityName = "Product"
				svc := NewCompositeService(cfg, repo, events.NewBus(), nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
				_, err := svc.Update(fixesCtx(), "p1", map[string]any{"status": "active"})
				if unavailable && !errors.Is(err, readErr) || !unavailable && !apperr.IsNotFound(err) {
					t.Fatalf("update error = %v", err)
				}
				if repo.wrote {
					t.Fatal("update persisted without validating the stored row")
				}
			})
		}
	}
}
