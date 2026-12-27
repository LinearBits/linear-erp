package loyalty

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type fakeLoyalty struct {
	plugincaps.SalesLoyaltyPort
	resolved map[string]any
	err      error
	got      map[string]any
}

func (f *fakeLoyalty) ResolveLoyaltyContext(_ context.Context, input map[string]any) (map[string]any, error) {
	f.got = input
	return f.resolved, f.err
}

func TestResolveContextNode(t *testing.T) {
	loyalty := &fakeLoyalty{resolved: map[string]any{"tier": "gold", "multiplier": 2.0}}
	input := map[string]any{"customer_id": "c1", "amount": 100.0}
	res, err := ResolveContextNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(), Env: nodes.Env{Loyalty: loyalty}, Inputs: map[string]any{"input": input},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("unexpected failure: %v %s", err, res.Error)
	}
	if !reflect.DeepEqual(loyalty.got, input) || !reflect.DeepEqual(res.Outputs["context"], loyalty.resolved) {
		t.Fatalf("got %#v, outputs %#v", loyalty.got, res.Outputs)
	}

	loyalty.err = errors.New("customer c1 has no loyalty account")
	if res, _ := (ResolveContextNode{}).Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{Loyalty: loyalty}, Inputs: map[string]any{"input": input}}); res.Error != "customer c1 has no loyalty account" {
		t.Fatalf("a service error must fail the node, got %q", res.Error)
	}
	if res, _ := (ResolveContextNode{}).Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{}, Inputs: map[string]any{"input": input}}); res.Error != "loyalty service is not configured" {
		t.Fatalf("a missing service must fail the node, got %q", res.Error)
	}
}

func TestFinalizeNode(t *testing.T) {
	cases := []struct {
		name string
		ctx  map[string]any
		want map[string]any
	}{
		{
			name: "points are the amount times the tier multiplier",
			ctx:  map[string]any{"amount": 100.0, "multiplier": 2.2, "tier": "gold"},
			want: map[string]any{"points_earned": 220.0, "multiplier": 2.2, "tier": "gold"},
		},
		{
			name: "a missing multiplier and tier default to bronze at one point per unit",
			ctx:  map[string]any{"amount": 25.0},
			want: map[string]any{"points_earned": 25.0, "multiplier": 1.0, "tier": "bronze"},
		},
		{
			name: "a negative multiplier counts as one",
			ctx:  map[string]any{"amount": 40.0, "multiplier": -3.0, "customer_tier": "silver"},
			want: map[string]any{"points_earned": 40.0, "multiplier": 1.0, "tier": "silver"},
		},
		{
			name: "points fixed by an earlier step win",
			ctx:  map[string]any{"amount": 100.0, "multiplier": 2.0, "points_earned": 500.0, "tier": "gold"},
			want: map[string]any{"points_earned": 500.0, "multiplier": 2.0, "tier": "gold", "points_fixed": true},
		},
		{
			name: "a rule can give no points with a multiplier of zero",
			ctx:  map[string]any{"amount": 100.0, "multiplier": 0.0, "tier": "gold"},
			want: map[string]any{"points_earned": 0.0, "multiplier": 0.0, "tier": "gold"},
		},
		{
			name: "and by fixing them at zero",
			ctx:  map[string]any{"amount": 100.0, "points_earned": 0.0, "tier": "gold"},
			want: map[string]any{"points_earned": 0.0, "multiplier": 1.0, "tier": "gold", "points_fixed": true},
		},
		{
			name: "points are rounded to two decimals",
			ctx:  map[string]any{"amount": 33.335, "multiplier": 1.5},
			want: map[string]any{"points_earned": 50.0, "multiplier": 1.5, "tier": "bronze"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := FinalizeNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Inputs: map[string]any{"context": tc.ctx}})
			if err != nil || res.Error != "" {
				t.Fatalf("unexpected failure: %v %s", err, res.Error)
			}
			if !reflect.DeepEqual(res.Outputs["result"], tc.want) {
				t.Fatalf("result = %#v, want %#v", res.Outputs["result"], tc.want)
			}
		})
	}
}
