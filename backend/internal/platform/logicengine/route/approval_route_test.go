package route

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func TestTrimString(t *testing.T) {
	cases := map[string]string{
		"manager":     "manager",
		"\"manager\"": "manager",
		"\"\"":        "",
		"\"":          "\"", // single quote, too short to strip
		"":            "",
	}
	for in, want := range cases {
		if got := trimString(in); got != want {
			t.Errorf("trimString(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCoerceRole(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"string", "approver", "approver"},
		{"quoted string", "\"approver\"", "approver"},
		{"trim whitespace", "  approver  ", "approver"},
		{"nil", nil, ""},
		{"json.Number int", json.Number("42"), "42"},
		{"float whole", float64(7), "7"},
		{"float fractional", float64(7.5), "7.5"},
		{"int", 13, "13"},
		{"int64", int64(99), "99"},
		{"uint", uint(5), "5"},
		{"stringer", stringerRole("role-x"), "role-x"},
		{"bool uncoercible", true, ""},
		{"map uncoercible", map[string]any{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := coerceRole(ctx, "role", c.in); got != c.want {
				t.Errorf("coerceRole(%v) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

type stringerRole string

func (s stringerRole) String() string { return string(s) }

func TestCoerceBool(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		in   any
		want bool
	}{
		{"true bool", true, true},
		{"false bool", false, false},
		{"string true", "true", true},
		{"string TRUE", "TRUE", true},
		{"string 1", "1", true},
		{"string false", "false", false},
		{"string 0", "0", false},
		{"empty string", "", false},
		{"json.Number nonzero", json.Number("1"), true},
		{"json.Number zero", json.Number("0"), false},
		{"int nonzero", 5, true},
		{"int zero", 0, false},
		{"float nonzero", float64(0.5), true},
		{"nil", nil, false},
		{"uncoercible", "yes", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := coerceBool(ctx, "auto_approve", c.in); got != c.want {
				t.Errorf("coerceBool(%v) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}

func TestBuildApproverChain(t *testing.T) {
	cases := []struct {
		name            string
		primary, second string
		want            []string
	}{
		{"both distinct", "a", "b", []string{"a", "b"}},
		{"secondary equals primary", "a", "a", []string{"a"}},
		{"empty secondary", "a", "", []string{"a"}},
		{"nothing named", "", "", []string{}},
		{"only secondary", "", "b", []string{"b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := buildApproverChain(c.primary, c.second); !reflect.DeepEqual(got, c.want) {
				t.Errorf("buildApproverChain(%q,%q) = %v, want %v", c.primary, c.second, got, c.want)
			}
		})
	}
}

func TestMapApprovalRouteOutput(t *testing.T) {
	ctx := context.Background()

	t.Run("non-string role coerced", func(t *testing.T) {
		out := mapApprovalRouteOutput(ctx, "purchase_order", map[string]any{
			"primary_approver_role":   json.Number("7"),
			"secondary_approver_role": float64(8),
		})
		if out.PrimaryApproverRole != "7" || out.SecondaryApproverRole != "8" {
			t.Fatalf("got primary=%q secondary=%q", out.PrimaryApproverRole, out.SecondaryApproverRole)
		}
		if !reflect.DeepEqual(out.ApproverChain, []string{"7", "8"}) {
			t.Fatalf("chain = %v", out.ApproverChain)
		}
	})

	t.Run("non-bool auto_approve coerced", func(t *testing.T) {
		out := mapApprovalRouteOutput(ctx, "purchase_order", map[string]any{"auto_approve": "true"})
		if !out.AutoApprove {
			t.Fatalf("auto_approve not coerced from string \"true\"")
		}
	})

	t.Run("empty output falls back to the default approvers", func(t *testing.T) {
		out := mapApprovalRouteOutput(ctx, "purchase_order", map[string]any{})
		if out.PrimaryApproverRole != "supervisor" {
			t.Fatalf("primary = %q, want supervisor", out.PrimaryApproverRole)
		}
		if !reflect.DeepEqual(out.ApproverChain, []string{"supervisor", "company_admin"}) {
			t.Fatalf("chain = %v, want [supervisor company_admin]", out.ApproverChain)
		}
		payroll := mapApprovalRouteOutput(ctx, "payroll_run", map[string]any{})
		if !reflect.DeepEqual(payroll.ApproverChain, []string{"company_admin"}) {
			t.Fatalf("payroll chain = %v, want [company_admin]", payroll.ApproverChain)
		}
		if !out.UsedLogic {
			t.Fatalf("UsedLogic should be true when output mapped")
		}
	})

	t.Run("secondary equals primary dedup", func(t *testing.T) {
		out := mapApprovalRouteOutput(ctx, "purchase_order", map[string]any{
			"primary_approver_role":   "boss",
			"secondary_approver_role": "boss",
		})
		if !reflect.DeepEqual(out.ApproverChain, []string{"boss"}) {
			t.Fatalf("chain = %v, want [boss]", out.ApproverChain)
		}
	})
}
