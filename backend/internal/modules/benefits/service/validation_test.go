package service

import (
	"slices"
	"testing"

	benefitstypes "github.com/LinearBits/linear-erp/internal/modules/benefits/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestRoundMoney(t *testing.T) {
	cases := map[float64]float64{
		0:        0,
		1.005:    1.01,
		2.675:    2.68,
		10.004:   10,
		99.995:   100,
		0.125:    0.13,
		-1.005:   -1.01,
		12345.67: 12345.67,
	}
	for in, want := range cases {
		if got := roundMoney(in); got != want {
			t.Errorf("roundMoney(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestNormalizeMoney(t *testing.T) {
	cases := []struct {
		name    string
		raw     any
		want    any
		present bool
		wantErr bool
	}{
		{"absent", nil, nil, false, false},
		{"empty string", "  ", "  ", false, false},
		{"numeric string", "12.345", 12.35, true, false},
		{"float", 3.0, 3.0, true, false},
		{"negative", -0.01, nil, false, true},
		{"not a number", "abc", nil, false, true},
		{"array", []any{"x"}, nil, false, true},
		{"too large", 1e13, nil, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := map[string]any{}
			if tc.raw != nil {
				data["cost"] = tc.raw
			}
			_, present, err := normalizeMoney(data, "cost")
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if present != tc.present {
				t.Fatalf("present = %v, want %v", present, tc.present)
			}
			if tc.raw != nil && data["cost"] != tc.want {
				t.Fatalf("cost = %#v, want %#v", data["cost"], tc.want)
			}
		})
	}
}

func TestNormalizePlanFields(t *testing.T) {
	data := map[string]any{"plan_code": " P1 ", "name": " Plan ", "plan_type": "Vision", "provider_name": " ", "employee_cost": "5.555"}
	if err := normalizePlanFields(data, false); err != nil {
		t.Fatal(err)
	}
	if data["plan_code"] != "P1" || data["name"] != "Plan" || data["plan_type"] != "vision" || data["provider_name"] != nil || data["employee_cost"] != 5.56 {
		t.Fatalf("normalized = %#v", data)
	}

	defaulted := map[string]any{"plan_code": "P2", "name": "Plan"}
	if err := normalizePlanFields(defaulted, false); err != nil || defaulted["plan_type"] != "medical" {
		t.Fatalf("plan_type defaults to medical: %#v %v", defaulted, err)
	}

	for name, bad := range map[string]map[string]any{
		"missing code":  {"name": "Plan"},
		"blank name":    {"plan_code": "P", "name": "  "},
		"bad type":      {"plan_code": "P", "name": "N", "plan_type": "pet"},
		"negative cost": {"plan_code": "P", "name": "N", "employer_cost": -5},
	} {
		if err := normalizePlanFields(bad, false); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}

	partial := map[string]any{"employee_cost": 7}
	if err := normalizePlanFields(partial, true); err != nil || partial["employee_cost"] != 7.0 {
		t.Fatalf("partial update: %#v %v", partial, err)
	}
	if err := normalizePlanFields(map[string]any{"plan_type": ""}, true); err == nil {
		t.Fatal("blank plan_type on update must be rejected")
	}
	if defaulted["pre_tax"] != false {
		t.Fatalf("pre_tax defaults to false (post-tax): %#v", defaulted)
	}
	if err := normalizePlanFields(map[string]any{"pre_tax": "yes"}, true); err == nil {
		t.Fatal("non-boolean pre_tax accepted")
	}
	if err := normalizePlanFields(map[string]any{"pre_tax": true}, true); err != nil {
		t.Fatal(err)
	}
}

func TestPlanTransitions(t *testing.T) {
	cases := []struct {
		from, to string
		ok       bool
	}{
		{"draft", "active", true},
		{"active", "retired", true},
		{"retired", "active", true},
		{"draft", "retired", false},
		{"active", "draft", false},
		{"retired", "draft", false},
	}
	for _, tc := range cases {
		if got := slices.Contains(benefitstypes.PlanTransitions, pluginkit.StatusTransition{From: tc.from, To: tc.to}); got != tc.ok {
			t.Errorf("%s -> %s = %v, want %v", tc.from, tc.to, got, tc.ok)
		}
	}
}

func TestNormalizeCoverage(t *testing.T) {
	data := map[string]any{}
	if err := normalizeCoverage(data, true); err != nil || data["coverage_level"] != "employee" {
		t.Fatalf("default coverage: %#v %v", data, err)
	}
	data = map[string]any{"coverage_level": "FAMILY"}
	if err := normalizeCoverage(data, false); err != nil || data["coverage_level"] != "family" {
		t.Fatalf("family: %#v %v", data, err)
	}
	if err := normalizeCoverage(map[string]any{"coverage_level": "pets"}, false); err == nil {
		t.Fatal("unknown coverage must be rejected")
	}
}
