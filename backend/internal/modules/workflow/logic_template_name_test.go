package workflow

import (
	"context"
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()
			appErr, ok := err.(*apperr.AppError)
			if !ok || appErr.Code != apperr.CodeBadRequest {
				t.Fatalf("expected bad request, got %T %v", err, err)
			}
		})
	}
}
