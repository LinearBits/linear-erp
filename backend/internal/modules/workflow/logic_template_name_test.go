package workflow

import (
	"context"
	"errors"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestLogicTemplateWritesRejectMissingName(t *testing.T) {
	svc := newUnitService()
	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "tenant template",
			call: func() error {
				_, err := svc.SaveLogicBundleTemplate(context.Background(), "pricing", workflowbundle.SaveTemplateRequest{})
				return err
			},
		},
		{
			name: "rename tenant template",
			call: func() error {
				_, err := svc.UpdateLogicTemplate(context.Background(), "tenant:tpl-1", workflowbundle.UpdateTemplateRequest{})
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

func TestLogicTemplateMutations_RefuseBuiltInTemplates(t *testing.T) {
	svc := newUnitService()
	for _, id := range []string{"platform:pricing.resolve", "variant:pricing.resolve.simple", "tenant-tier:t1"} {
		if _, err := svc.UpdateLogicTemplate(context.Background(), id, workflowbundle.UpdateTemplateRequest{Name: "Custom"}); err == nil || !apperr.IsForbidden(err) {
			t.Errorf("UpdateLogicTemplate(%q) = %v, want forbidden", id, err)
		}
		if err := svc.DeleteLogicTemplate(context.Background(), id); err == nil || !apperr.IsForbidden(err) {
			t.Errorf("DeleteLogicTemplate(%q) = %v, want forbidden", id, err)
		}
	}
	if err := svc.DeleteLogicTemplate(context.Background(), "unknown"); err == nil {
		t.Fatal("expected DeleteLogicTemplate(unknown) to fail")
	}
}
