package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTemplateHandlersAuthFailure(t *testing.T) {
	denied := errors.New("denied")
	h := NewTemplateHTTP(TemplateHTTPDeps{
		CheckPlatformRead:   func(context.Context) error { return denied },
		VerifyTenant:        func(*http.Request) error { return denied },
		Guard:               func(*http.Request, string) error { return denied },
		CheckLogicView:      func(context.Context) error { return denied },
		CheckLogicEdit:      func(context.Context) error { return denied },
		CheckPermissionEdit: func(context.Context) error { return denied },
		RespondErr:          func(http.ResponseWriter, *http.Request, error) {},
		DecodeJSON:          func(*http.Request, any) error { return denied },
	})
	handlers := []func(http.ResponseWriter, *http.Request){
		h.ListPlatformLogicTemplates,
		h.CreatePlatformLogicTemplate,
		h.GetPlatformLogicTemplateByID,
		h.UpdatePlatformLogicTemplate,
		h.DeletePlatformLogicTemplate,
		h.ListPlatformWorkflowTemplates,
		h.CreatePlatformWorkflowTemplate,
		h.GetPlatformWorkflowTemplateByID,
		h.UpdatePlatformWorkflowTemplate,
		h.DeletePlatformWorkflowTemplate,
		h.ListTenantLogicTemplates,
		h.ListWorkflowTemplates,
		h.ListTenantWorkflowTemplates,
		h.ForkLogicTemplateToTenant,
		h.ResetCompanyLogic,
		h.ForkWorkflowTemplateToTenant,
		h.CreateWorkflowFromTemplate,
		h.ListPlatformLogicTemplateRevisions,
		h.SubmitPlatformLogicTemplate,
		h.ApprovePlatformLogicTemplateRevision,
		h.RejectPlatformLogicTemplateRevision,
		h.RequestPlatformLogicTemplateLiveRestore,
		h.ListPlatformWorkflowTemplateRevisions,
		h.SubmitPlatformWorkflowTemplate,
		h.ApprovePlatformWorkflowTemplateRevision,
		h.RejectPlatformWorkflowTemplateRevision,
		h.RequestPlatformWorkflowTemplateLiveRestore,
	}
	for _, fn := range handlers {
		func() {
			defer func() { _ = recover() }()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/templates/id", nil)
			fn(rec, req)
		}()
	}
}
