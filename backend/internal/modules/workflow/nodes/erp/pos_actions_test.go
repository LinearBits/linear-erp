package erp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// pos-apply-discount could never run: it is not offered or registered.
func TestApplyDiscountNodeIsNotRegistered(t *testing.T) {
	if _, ok := nodes.Default.Create("pos-apply-discount"); ok {
		t.Fatal("pos-apply-discount always failed; it must not be registered")
	}
}

func printReceipt(t *testing.T, env nodes.Env, inputs map[string]any) nodes.NodeResult {
	t.Helper()
	res, err := PrintReceiptNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: env, Inputs: inputs})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	return res
}

// The receipt node used to queue a print job and a notification nothing read.
// Email goes through the sales module's receipt function; the modes with no
// consumer fail.
func TestPrintReceiptNodeEmailsThroughTheSalesReceiptFunction(t *testing.T) {
	crud := &stubCRUD{}
	fn := &stubFunctions{results: map[string]any{
		"emailSaleReceipt": map[string]any{"status": "sent", "to": "ada@example.test", "receipt_type": "copy", "copy_number": 2.0},
	}}
	env := nodes.Env{CRUD: crud, Functions: fn}

	res := printReceipt(t, env, map[string]any{"saleId": "sale-1", "recipient": " ada@example.test "})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if call := fn.calls["emailSaleReceipt"]; call["sale_id"] != "sale-1" || call["to"] != "ada@example.test" || len(call) != 2 {
		t.Fatalf("the function takes exactly sale_id and to, got %#v", call)
	}
	if res.Outputs["saleId"] != "sale-1" || res.Outputs["recipient"] != "ada@example.test" || res.Outputs["receiptType"] != "copy" || res.Outputs["copyNumber"] != 2.0 {
		t.Fatalf("outputs = %#v", res.Outputs)
	}
	if _, invented := res.Outputs["printJobId"]; invented {
		t.Fatal("no print job exists, so no print job id may be reported")
	}
	if crud.created != nil {
		t.Fatalf("the node must not write notifications, got %#v", crud.created)
	}

	fn.err = errors.New("workflow owner: not allowed to run emailSaleReceipt (needs sale:view)")
	if res := printReceipt(t, env, map[string]any{"saleId": "sale-1", "recipient": "ada@example.test"}); !strings.Contains(res.Error, "not allowed to run emailSaleReceipt") {
		t.Fatalf("a refused send must fail the node with the reason, got %q", res.Error)
	}
}

func TestPrintReceiptNodeRefusesWhatNothingDelivers(t *testing.T) {
	fn := &stubFunctions{}
	env := nodes.Env{CRUD: &stubCRUD{}, Functions: fn}
	cases := []struct {
		name   string
		inputs map[string]any
		want   string
	}{
		{"missing sale", map[string]any{"recipient": "a@b.test"}, "saleId is required"},
		{"missing recipient", map[string]any{"saleId": "s1"}, "recipient is required"},
	}
	for _, tc := range cases {
		if res := printReceipt(t, env, tc.inputs); !strings.Contains(res.Error, tc.want) || len(res.Outputs) != 0 {
			t.Fatalf("%s: want error containing %q and no outputs, got %q %#v", tc.name, tc.want, res.Error, res.Outputs)
		}
	}
	if len(fn.calls) != 0 {
		t.Fatalf("a refused request must not reach the ERP, got %v", fn.calls)
	}
	if res := printReceipt(t, nodes.Env{}, map[string]any{"saleId": "s1", "recipient": "a@b.test"}); !strings.Contains(res.Error, "not configured") {
		t.Fatalf("without the ERP functions port the node must say so, got %q", res.Error)
	}
}
