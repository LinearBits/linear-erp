package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type tillAuthOnly struct {
	plugincaps.AuthorizationPort
}

type tillScopedAuth struct {
	plugincaps.AuthorizationPort
	branches []string
	limited  bool
	gotRes   string
	gotAct   string
}

func (s *tillScopedAuth) BranchLimit(_ context.Context, resource, action string) ([]string, bool) {
	s.gotRes = resource
	s.gotAct = action
	return s.branches, s.limited
}

func (s *tillScopedAuth) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func TestTillOrdersStrictBranchLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("positive unlimited RoleRecordScope allows all branches", func(t *testing.T) {
		reg := pluginkit.NewServiceRegistry()
		scoped := &tillScopedAuth{limited: false}
		reg.Register(string(pluginkit.AuthorizationCapability), scoped)

		ids, limited := plugincaps.StrictBranchLimit(ctx, pluginkit.AuthorizationFromRegistry(reg), "pos", plugincaps.ActionAccess)
		if limited || ids != nil {
			t.Fatalf("expected unlimited access, got ids=%v limited=%v", ids, limited)
		}
		if scoped.gotRes != "pos" || scoped.gotAct != plugincaps.ActionAccess {
			t.Fatalf("unexpected resource/action: %q/%q", scoped.gotRes, scoped.gotAct)
		}
	})

	t.Run("positive branch-limited RoleRecordScope returns granted branches", func(t *testing.T) {
		reg := pluginkit.NewServiceRegistry()
		reg.Register(string(pluginkit.AuthorizationCapability), &tillScopedAuth{branches: []string{"wh-1"}, limited: true})

		ids, limited := plugincaps.StrictBranchLimit(ctx, pluginkit.AuthorizationFromRegistry(reg), "pos", plugincaps.ActionAccess)
		if !limited || len(ids) != 1 || ids[0] != "wh-1" {
			t.Fatalf("expected [wh-1] limited=true, got ids=%v limited=%v", ids, limited)
		}
	})

	t.Run("negative nil auth fails closed instead of widening", func(t *testing.T) {
		ids, limited := plugincaps.StrictBranchLimit(ctx, nil, "pos", plugincaps.ActionAccess)
		if !limited || len(ids) != 0 {
			t.Fatalf("expected fail-closed (nil, true), got ids=%v limited=%v", ids, limited)
		}
	})

	t.Run("negative AuthorizationPort without RoleRecordScope fails closed through proxy", func(t *testing.T) {
		reg := pluginkit.NewServiceRegistry()
		reg.Register(string(pluginkit.AuthorizationCapability), tillAuthOnly{})

		ids, limited := plugincaps.StrictBranchLimit(ctx, pluginkit.AuthorizationFromRegistry(reg), "pos", plugincaps.ActionAccess)
		if !limited || len(ids) != 0 {
			t.Fatalf("expected fail-closed (nil, true), got ids=%v limited=%v", ids, limited)
		}
	})

	t.Run("negative empty registry fails closed through proxy", func(t *testing.T) {
		reg := pluginkit.NewServiceRegistry()

		ids, limited := plugincaps.StrictBranchLimit(ctx, pluginkit.AuthorizationFromRegistry(reg), "pos", plugincaps.ActionAccess)
		if !limited || len(ids) != 0 {
			t.Fatalf("expected fail-closed (nil, true), got ids=%v limited=%v", ids, limited)
		}
	})

	t.Run("negative limited empty slice stays limited", func(t *testing.T) {
		reg := pluginkit.NewServiceRegistry()
		reg.Register(string(pluginkit.AuthorizationCapability), &tillScopedAuth{branches: nil, limited: true})

		ids, limited := plugincaps.StrictBranchLimit(ctx, pluginkit.AuthorizationFromRegistry(reg), "pos", plugincaps.ActionAccess)
		if !limited || len(ids) != 0 {
			t.Fatalf("expected limited=true len=0, got ids=%v limited=%v", ids, limited)
		}
	})
}
