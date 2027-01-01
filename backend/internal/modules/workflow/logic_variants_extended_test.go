package workflow

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logic"
)

func TestExtendedLogicTemplateVariants_EvaluateInZen(t *testing.T) {
	zen := logic.NewZen()

	cases := []struct {
		name      string
		file      string
		input     map[string]any
		wantField string
		wantVal   any
	}{
		{
			name:      "finance expense strict over cap",
			file:      "logic_templates/finance_expense_strict.jdm.json",
			input:     map[string]any{"amount": 12000, "has_receipt": true, "category": "travel"},
			wantField: "allowed",
			wantVal:   false,
		},
		{
			name:      "finance expense strict receipt required",
			file:      "logic_templates/finance_expense_strict.jdm.json",
			input:     map[string]any{"amount": 120, "has_receipt": false, "category": "supplies"},
			wantField: "requires_receipt",
			wantVal:   true,
		},
		{
			name:      "finance expense strict small auto approve",
			file:      "logic_templates/finance_expense_strict.jdm.json",
			input:     map[string]any{"amount": 25, "has_receipt": true, "category": "supplies"},
			wantField: "auto_approve",
			wantVal:   true,
		},
		{
			name:      "purchasing po strict requires rfq",
			file:      "logic_templates/purchasing_po_strict.jdm.json",
			input:     map[string]any{"total_amount": 8000, "requester_role": "supervisor"},
			wantField: "requires_rfq",
			wantVal:   true,
		},
		{
			name:      "purchasing po strict small admin auto approve",
			file:      "logic_templates/purchasing_po_strict.jdm.json",
			input:     map[string]any{"total_amount": 300, "requester_role": "company_admin"},
			wantField: "auto_approve",
			wantVal:   true,
		},
		{
			name:      "sales credit strict high risk blocked",
			file:      "logic_templates/sales_credit_strict.jdm.json",
			input:     map[string]any{"order_total": 1500, "available_credit": 5000, "risk_tier": "high"},
			wantField: "approved",
			wantVal:   false,
		},
		{
			name:      "sales credit strict approved",
			file:      "logic_templates/sales_credit_strict.jdm.json",
			input:     map[string]any{"order_total": 800, "available_credit": 5000, "risk_tier": "low"},
			wantField: "approved",
			wantVal:   true,
		},
		{
			name:      "support sla vip urgent",
			file:      "logic_templates/support_sla_vip.jdm.json",
			input:     map[string]any{"priority": "urgent", "customer_tier": "bronze", "category": "outage"},
			wantField: "resolution_hours",
			wantVal:   float64(2),
		},
		{
			name:      "support sla vip gold customer",
			file:      "logic_templates/support_sla_vip.jdm.json",
			input:     map[string]any{"priority": "normal", "customer_tier": "gold", "category": "billing"},
			wantField: "resolution_hours",
			wantVal:   float64(4),
		},
		{
			name:      "inventory reorder aggressive critical",
			file:      "logic_templates/inventory_reorder_aggressive.jdm.json",
			input:     map[string]any{"on_hand": 4, "reorder_point": 10, "reorder_quantity": 20, "max_stock_level": 50},
			wantField: "priority",
			wantVal:   "urgent",
		},
		{
			name:      "inventory reorder aggressive safety buffer",
			file:      "logic_templates/inventory_reorder_aggressive.jdm.json",
			input:     map[string]any{"on_hand": 8, "reorder_point": 10, "reorder_quantity": 20, "max_stock_level": 50},
			wantField: "priority",
			wantVal:   "normal",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := logicTemplateFS.ReadFile(tc.file)
			if err != nil {
				t.Fatalf("read %s: %v", tc.file, err)
			}
			res, err := zen.Evaluate(raw, tc.input)
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.file, err)
			}
			if got := res[tc.wantField]; got != tc.wantVal {
				t.Fatalf("%s[%q] = %#v, want %#v (full output: %#v)", tc.file, tc.wantField, got, tc.wantVal, res)
			}
		})
	}
}
