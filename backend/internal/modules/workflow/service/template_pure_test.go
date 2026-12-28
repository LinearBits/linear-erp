package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type allowTemplateAuthorization struct{}

func (allowTemplateAuthorization) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (allowTemplateAuthorization) CheckPermission(context.Context, string, string) error { return nil }
func (allowTemplateAuthorization) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}
func (allowTemplateAuthorization) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (allowTemplateAuthorization) PassesDataScope(context.Context, string, map[string]any) bool {
	return true
}
func (allowTemplateAuthorization) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (allowTemplateAuthorization) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (allowTemplateAuthorization) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func TestTemplateService_InvalidCreateReturnsBadRequest(t *testing.T) {
	previous := authz.Load()
	SetAuthorizationPort(allowTemplateAuthorization{})
	t.Cleanup(func() { authz.Store(previous) })
	ts := &TemplateService{}
	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "logic template",
			call: func() error {
				_, err := ts.CreatePlatformLogicTemplate(context.Background(), UpsertPlatformLogicTemplateRequest{})
				return err
			},
		},
		{
			name: "workflow template",
			call: func() error {
				_, err := ts.CreatePlatformWorkflowTemplate(context.Background(), UpsertPlatformWorkflowTemplateRequest{})
				return err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			var appErr *apperr.AppError
			ok := errors.As(err, &appErr)
			if !ok || appErr.Code != apperr.CodeBadRequest {
				t.Fatalf("expected bad request, got %T %v", err, err)
			}
		})
	}
}

func TestPlatformWorkflowTemplateIDs(t *testing.T) {
	if platformWorkflowTemplateID("abc") != "platform-wf:abc" {
		t.Fatal("platform id prefix")
	}
	if tenantWorkflowTemplateID("xyz") != "tenant-wf:xyz" {
		t.Fatal("tenant id prefix")
	}
}

func TestPlatformWorkflowToCanvasTemplate(t *testing.T) {
	pt := wftypes.PlatformWorkflowTemplate{
		ID:          "tpl-1",
		Name:        "Order flow",
		Description: "desc",
		Data:        json.RawMessage(`{"nodes":[{"id":"n1"}],"edges":[]}`),
	}
	out := platformWorkflowToCanvasTemplate(pt)
	if out.ID != "platform-wf:tpl-1" || out.Name != "Order flow" {
		t.Fatalf("got %+v", out)
	}
	if len(out.Nodes) != 1 {
		t.Fatalf("expected parsed nodes, got %d", len(out.Nodes))
	}
}

func TestPlatformLogicTemplateSnapshot(t *testing.T) {
	tpl := &wftypes.PlatformLogicTemplate{
		LogicKey:       "sales.approve",
		VariantKey:     "strict",
		Name:           "Approve",
		Description:    "desc",
		Representation: "decisionTable",
		Tags:           []string{"sales"},
		TableContent:   json.RawMessage(`{"table":true}`),
		GraphData:      json.RawMessage(`{"nodes":[]}`),
		InputSchema:    json.RawMessage(`{"type":"object"}`),
		OutputSchema:   json.RawMessage(`{"type":"object"}`),
	}
	snap := platformLogicTemplateSnapshot(tpl)
	if snap["logicKey"] != "sales.approve" || snap["variantKey"] != "strict" || snap["name"] != "Approve" || snap["description"] != "desc" {
		t.Fatalf("got %#v", snap)
	}
	if len(snap["tableContent"].(json.RawMessage)) == 0 || len(snap["graphData"].(json.RawMessage)) == 0 {
		t.Fatalf("expected raw content in snapshot: %#v", snap)
	}
}

func TestPlatformWorkflowTemplateSnapshot(t *testing.T) {
	tpl := &wftypes.PlatformWorkflowTemplate{
		TemplateKey: "order-flow",
		Name:        "Order",
		Description: "desc",
		Icon:        "box",
		Tags:        []string{"ops"},
		Trigger:     "manual",
		Category:    "ops",
		Data:        json.RawMessage(`{"nodes":[]}`),
	}
	snap := platformWorkflowTemplateSnapshot(tpl)
	if snap["templateKey"] != "order-flow" || snap["name"] != "Order" || snap["icon"] != "box" || snap["category"] != "ops" {
		t.Fatalf("got %#v", snap)
	}
}

func TestApplyPlatformLogicTemplateSnapshot(t *testing.T) {
	tpl := &wftypes.PlatformLogicTemplate{}
	raw := json.RawMessage(`{"name":"Updated","tags":["a"],"description":"d","representation":"graph","tableContent":{"table":true},"graphData":{"nodes":[]},"inputSchema":{"type":"object"},"outputSchema":{"type":"object"}}`)
	if err := applyPlatformLogicTemplateSnapshot(tpl, raw); err != nil {
		t.Fatal(err)
	}
	if tpl.Name != "Updated" || tpl.Description != "d" || len(tpl.Tags) != 1 || tpl.Representation != "graph" {
		t.Fatalf("got %+v", tpl)
	}
	if len(tpl.TableContent) == 0 || len(tpl.GraphData) == 0 || len(tpl.InputSchema) == 0 || len(tpl.OutputSchema) == 0 {
		t.Fatalf("got %+v", tpl)
	}
	if err := applyPlatformLogicTemplateSnapshot(tpl, json.RawMessage(`{`)); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestApplyPlatformWorkflowTemplateSnapshot(t *testing.T) {
	tpl := &wftypes.PlatformWorkflowTemplate{}
	raw := json.RawMessage(`{"name":"WF","description":"desc","icon":"zap","tags":["a"],"trigger":"manual","category":"ops","data":{"nodes":[]}}`)
	if err := applyPlatformWorkflowTemplateSnapshot(tpl, raw); err != nil {
		t.Fatal(err)
	}
	if tpl.Name != "WF" || tpl.Description != "desc" || tpl.Icon != "zap" || len(tpl.Tags) != 1 || tpl.Trigger != "manual" || tpl.Category != "ops" || len(tpl.Data) == 0 {
		t.Fatalf("got %+v", tpl)
	}
	if err := applyPlatformWorkflowTemplateSnapshot(tpl, json.RawMessage(`{`)); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

// A revision id of another template in an approve or reject path is the
// caller's mistake: a 404, not a server error.
func TestRevisionOfAnotherTemplateIsNotFound(t *testing.T) {
	rev := &coderevision.Revision{ID: "rev-1", ResourceType: coderevision.ResourcePlatformLogicTemplate, ResourceID: "tpl-other"}
	if err := revisionBelongs(rev, coderevision.ResourcePlatformLogicTemplate, "tpl-other", "rev-1"); err != nil {
		t.Fatalf("own revision refused: %v", err)
	}
	for _, tc := range []struct{ resourceType, id string }{
		{coderevision.ResourcePlatformLogicTemplate, "tpl-1"},
		{coderevision.ResourcePlatformWorkflowTemplate, "tpl-other"},
	} {
		if err := revisionBelongs(rev, tc.resourceType, tc.id, "rev-1"); !apperr.IsNotFound(err) {
			t.Fatalf("%s/%s: want not found, got %v", tc.resourceType, tc.id, err)
		}
	}
}
