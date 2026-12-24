package online

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubAuthOnly struct {
	plugincaps.AuthorizationPort
}

type stubScopedAuth struct {
	plugincaps.AuthorizationPort
	branches []string
	limited  bool
	gotRes   string
	gotAct   string
}

func (s *stubScopedAuth) BranchLimit(_ context.Context, resource, action string) ([]string, bool) {
	s.gotRes = resource
	s.gotAct = action
	return s.branches, s.limited
}

func (s *stubScopedAuth) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

type emptyRows struct{ pgx.Rows }

func (emptyRows) Close()                                       {}
func (emptyRows) Err() error                                   { return nil }
func (emptyRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (emptyRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (emptyRows) Next() bool                                   { return false }
func (emptyRows) Scan(...any) error                            { return nil }
func (emptyRows) Values() ([]any, error)                       { return nil, nil }
func (emptyRows) RawValues() [][]byte                          { return nil }
func (emptyRows) Conn() *pgx.Conn                              { return nil }

type noRows struct{}

func (noRows) Scan(...any) error { return pgx.ErrNoRows }

type capturingPool struct {
	db.Pool
	lastArgs []any
}

func (p *capturingPool) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	p.lastArgs = append([]any(nil), args...)
	return emptyRows{}, nil
}

func (p *capturingPool) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return noRows{}
}

func TestListBranchAndTenantScope(t *testing.T) {
	t.Parallel()

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1"})

	t.Run("positive unlimited RoleRecordScope queries all branches inside tenant/company", func(t *testing.T) {
		pool := &capturingPool{}
		reg := pluginkit.NewServiceRegistry()
		scoped := &stubScopedAuth{limited: false}
		reg.Register(string(pluginkit.AuthorizationCapability), scoped)
		svc := New(pluginkit.ServiceDeps{DB: pool, Registry: reg}, nil)

		if _, err := svc.List(ctx, ListRequest{}); err != nil {
			t.Fatalf("List returned error: %v", err)
		}
		if scoped.gotRes != pluginID || scoped.gotAct != plugincaps.ActionView {
			t.Fatalf("unexpected BranchLimit args: resource=%q action=%q", scoped.gotRes, scoped.gotAct)
		}
		if pool.lastArgs[0] != "t-1" || pool.lastArgs[1] != "c-1" {
			t.Fatalf("unexpected tenant/company args: %v, %v", pool.lastArgs[0], pool.lastArgs[1])
		}
		branches, _ := pool.lastArgs[2].([]string)
		if branches != nil {
			t.Fatalf("expected nil branches for unlimited caller, got %#v", branches)
		}
	})

	t.Run("positive limited RoleRecordScope passes only granted branches", func(t *testing.T) {
		pool := &capturingPool{}
		reg := pluginkit.NewServiceRegistry()
		reg.Register(string(pluginkit.AuthorizationCapability), &stubScopedAuth{branches: []string{"wh-a", "wh-b"}, limited: true})
		svc := New(pluginkit.ServiceDeps{DB: pool, Registry: reg}, nil)

		if _, err := svc.List(ctx, ListRequest{}); err != nil {
			t.Fatalf("List returned error: %v", err)
		}
		branches, ok := pool.lastArgs[2].([]string)
		if !ok || branches == nil || len(branches) != 2 || branches[0] != "wh-a" || branches[1] != "wh-b" {
			t.Fatalf("expected [wh-a wh-b], got %#v", pool.lastArgs[2])
		}
	})

	negativeCases := []struct {
		name string
		svc  func(pool *capturingPool) *Service
	}{
		{
			name: "negative nil auth fails closed to non-nil empty branch slice",
			svc: func(pool *capturingPool) *Service {
				return &Service{deps: pluginkit.ServiceDeps{DB: pool}}
			},
		},
		{
			name: "negative AuthorizationPort without RoleRecordScope fails closed",
			svc: func(pool *capturingPool) *Service {
				reg := pluginkit.NewServiceRegistry()
				reg.Register(string(pluginkit.AuthorizationCapability), stubAuthOnly{})
				return New(pluginkit.ServiceDeps{DB: pool, Registry: reg}, nil)
			},
		},
		{
			name: "negative unregistered AuthorizationCapability fails closed",
			svc: func(pool *capturingPool) *Service {
				return New(pluginkit.ServiceDeps{DB: pool, Registry: pluginkit.NewServiceRegistry()}, nil)
			},
		},
		{
			name: "negative limited RoleRecordScope with nil branches fails closed",
			svc: func(pool *capturingPool) *Service {
				reg := pluginkit.NewServiceRegistry()
				reg.Register(string(pluginkit.AuthorizationCapability), &stubScopedAuth{branches: nil, limited: true})
				return New(pluginkit.ServiceDeps{DB: pool, Registry: reg}, nil)
			},
		},
	}

	for _, tc := range negativeCases {
		t.Run(tc.name, func(t *testing.T) {
			pool := &capturingPool{}
			if _, err := tc.svc(pool).List(ctx, ListRequest{}); err != nil {
				t.Fatalf("List returned error: %v", err)
			}
			branches, ok := pool.lastArgs[2].([]string)
			if !ok || branches == nil || len(branches) != 0 {
				t.Fatalf("expected non-nil empty branch slice (fail-closed), got %#v", pool.lastArgs[2])
			}
		})
	}

	t.Run("tenant isolation passes caller tenant and company separately", func(t *testing.T) {
		pool := &capturingPool{}
		reg := pluginkit.NewServiceRegistry()
		reg.Register(string(pluginkit.AuthorizationCapability), &stubScopedAuth{branches: []string{"wh-2"}, limited: true})
		svc := New(pluginkit.ServiceDeps{DB: pool, Registry: reg}, nil)
		otherCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-2", CompanyID: "c-2"})

		if _, err := svc.List(otherCtx, ListRequest{}); err != nil {
			t.Fatalf("List returned error: %v", err)
		}
		if pool.lastArgs[0] != "t-2" || pool.lastArgs[1] != "c-2" {
			t.Fatalf("expected t-2/c-2 isolation args, got %v/%v", pool.lastArgs[0], pool.lastArgs[1])
		}
	})
}
