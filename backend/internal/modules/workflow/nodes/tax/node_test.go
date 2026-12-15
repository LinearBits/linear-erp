package tax

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type fakeTax struct {
	plugincaps.TaxCalculationPort
	lines     map[string]any
	totals    map[string]any
	err       error
	gotLines  map[string]any
	gotTotals map[string]any
}

func (f *fakeTax) EvaluateDocumentLines(_ context.Context, input map[string]any) (map[string]any, error) {
	f.gotLines = input
	return f.lines, f.err
}

func (f *fakeTax) FinalizeDocumentTax(_ context.Context, ctx map[string]any) (map[string]any, error) {
	f.gotTotals = ctx
	return f.totals, f.err
}

func execute(node nodes.ExecutableNode, env any, inputs map[string]any) nodes.NodeResult {
	res, _ := node.Execute(nodes.NodeContext{Ctx: context.Background(), Env: env, Inputs: inputs})
	return res
}

func TestEvaluateLinesNode(t *testing.T) {
	tax := &fakeTax{lines: map[string]any{"lines": []any{map[string]any{"tax": 14.0}}}}
	document := map[string]any{"items": []any{map[string]any{"line_total": 100.0}}}
	res := execute(EvaluateLinesNode{}, nodes.Env{Tax: tax}, map[string]any{"input": document})
	if res.Error != "" || !reflect.DeepEqual(tax.gotLines, document) || !reflect.DeepEqual(res.Outputs["context"], tax.lines) {
		t.Fatalf("the document must reach the tax service and its lines must be the context: %q %#v %#v", res.Error, tax.gotLines, res.Outputs)
	}
}

func TestFinalizeDocumentNode(t *testing.T) {
	tax := &fakeTax{totals: map[string]any{"subtotal": 100.0, "total_tax": 14.0, "grand_total": 114.0}}
	lines := map[string]any{"lines": []any{map[string]any{"tax": 14.0}}}
	res := execute(FinalizeDocumentNode{}, nodes.Env{Tax: tax}, map[string]any{"context": lines})
	if res.Error != "" || !reflect.DeepEqual(tax.gotTotals, lines) || !reflect.DeepEqual(res.Outputs["result"], tax.totals) {
		t.Fatalf("the totals must be the tax service's own: %q %#v %#v", res.Error, tax.gotTotals, res.Outputs)
	}
}

func TestTaxNodesFailWithoutOrOnServiceErrors(t *testing.T) {
	inputs := map[string]any{"input": map[string]any{}, "context": map[string]any{}}
	failing := nodes.Env{Tax: &fakeTax{err: errors.New("no tax zone for this company")}}
	for name, node := range map[string]nodes.ExecutableNode{
		"tax-evaluate-lines": EvaluateLinesNode{}, "tax-finalize-document": FinalizeDocumentNode{},
	} {
		if res := execute(node, nodes.Env{}, inputs); res.Error != "tax service is not configured" || len(res.Outputs) != 0 {
			t.Fatalf("%s without a tax service: %q %#v", name, res.Error, res.Outputs)
		}
		if res := execute(node, failing, inputs); res.Error != "no tax zone for this company" || len(res.Outputs) != 0 {
			t.Fatalf("%s must fail with the service error, got %q %#v", name, res.Error, res.Outputs)
		}
	}
}
