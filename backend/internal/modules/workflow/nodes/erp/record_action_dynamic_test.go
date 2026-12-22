package erp

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

type dynamicCRUDStub struct{}

func (dynamicCRUDStub) Create(context.Context, string, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (dynamicCRUDStub) Update(context.Context, string, string, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (dynamicCRUDStub) Get(_ context.Context, _ string, id string) (map[string]any, error) {
	return map[string]any{"id": id, "status": "certified"}, nil
}
func (dynamicCRUDStub) List(context.Context, string, map[string]any, int, int) ([]map[string]any, int, error) {
	return nil, 0, nil
}
func (dynamicCRUDStub) Delete(context.Context, string, string) error { return nil }

type dynamicFuncStub struct {
	calledFn string
	payload  map[string]any
}

func (f *dynamicFuncStub) Call(_ context.Context, fn string, payload map[string]any) (any, error) {
	f.calledFn = fn
	f.payload = payload
	return map[string]any{"ok": true}, nil
}

func (dynamicFuncStub) ResolveLifecycle(entityType, action string) (nodes.DynamicLifecycleSpec, bool) {
	if entityType == "Product" && action == "certify" {
		return nodes.DynamicLifecycleSpec{
			Function:       "certifyProduct",
			EntityType:     "Product",
			Verb:           "certify",
			IDKey:          "product_id",
			ReasonKey:      "note",
			ReasonRequired: true,
		}, true
	}
	return nodes.DynamicLifecycleSpec{}, false
}

func TestRecordActionNode_ExecutesDynamicLifecycleVerb(t *testing.T) {
	fn := &dynamicFuncStub{}
	res, err := (RecordActionNode{}).Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: nodes.Env{
			CRUD:      dynamicCRUDStub{},
			Functions: fn,
		},
		Inputs: map[string]any{
			"entityType": "Product",
			"entityId":   "prod-42",
			"action":     "certify",
			"reason":     "passed QA",
		},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("unexpected error: err=%v nodeErr=%s", err, res.Error)
	}
	if fn.calledFn != "certifyProduct" {
		t.Fatalf("calledFn = %q, want certifyProduct", fn.calledFn)
	}
	if fn.payload["product_id"] != "prod-42" || fn.payload["note"] != "passed QA" {
		t.Fatalf("payload = %#v", fn.payload)
	}
	if res.Outputs["status"] != "certified" {
		t.Fatalf("status = %#v", res.Outputs["status"])
	}
}
