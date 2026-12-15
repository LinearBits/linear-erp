package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
)

// PackBundleKinds: the workflow module installs the industry packs' built-in
// workflows and business rules.
func (m *WorkflowModule) PackBundleKinds() []string {
	return []string{industrypacks.KindWorkflow, industrypacks.KindLogic}
}

// PackBundleApp is the app a bundle works for, which must be on although
// workflow (always on) installs it: a business rule's is the app its key is
// named after (promotions.stack_policy decides for promotions, though sales
// evaluates it), and a workflow's the app its built-in template is filed
// under (the low stock workflow answers inventory's stock.low).
func (m *WorkflowModule) PackBundleApp(b industrypacks.Bundle) string {
	switch b.Kind {
	case industrypacks.KindLogic:
		app, _, _ := strings.Cut(b.LogicKey, ".")
		return app
	case industrypacks.KindWorkflow:
		if t := builtinTemplateByID(b.Template); t != nil {
			for _, tag := range t.Tags {
				if tag != "erp" {
					return tag
				}
			}
		}
	}
	return ""
}

// InstallPackBundle installs a pack's workflow (switched off) or business rule
// (as a draft) in the caller's company.
func (m *WorkflowModule) InstallPackBundle(ctx context.Context, b industrypacks.Bundle, language string) (industrypacks.Outcome, error) {
	m.wire()
	switch b.Kind {
	case industrypacks.KindWorkflow:
		return m.svc.installPackWorkflow(ctx, b.Template, language)
	case industrypacks.KindLogic:
		return m.svc.installPackLogic(ctx, b.LogicKey, b.Template)
	default:
		return industrypacks.Outcome{}, fmt.Errorf("workflow cannot install %s bundles", b.Kind)
	}
}

// installPackWorkflow makes a workflow from a built-in template, switched off,
// unless the company has one made from it already.
func (s *Service) installPackWorkflow(ctx context.Context, templateID, language string) (industrypacks.Outcome, error) {
	if builtinTemplateByID(templateID) == nil {
		return industrypacks.Outcome{}, fmt.Errorf("no built-in workflow template %q", templateID)
	}
	tag := "from-template:" + templateID
	const pageSize = 100
	for page := 1; ; page++ {
		workflows, err := s.ListWorkflows(ctx, page, pageSize)
		if err != nil {
			return industrypacks.Outcome{}, err
		}
		for _, wf := range workflows {
			if slices.Contains(wf.Tags, tag) {
				return industrypacks.Outcome{Status: industrypacks.StatusAlreadyPresent}, nil
			}
		}
		if len(workflows) < pageSize {
			break
		}
	}
	if _, err := s.CreateWorkflowFromCanvasTemplate(ctx, templateID, wftypes.InstantiateTemplateRequest{Language: language}); err != nil {
		return industrypacks.Outcome{}, err
	}
	return industrypacks.Outcome{Status: industrypacks.StatusApplied, Reason: "switched off until you turn it on under Workflows"}, nil
}

// installPackLogic installs a built-in template as the draft of the company's
// rule. A rule the company already wrote is left alone; one that already holds
// the template's tables is the template, installed before.
func (s *Service) installPackLogic(ctx context.Context, logicKey, templateID string) (industrypacks.Outcome, error) {
	current, err := s.draftLogicBundle(ctx, logicKey)
	if err != nil {
		return industrypacks.Outcome{}, err
	}
	if current.Provenance.Source == wftypes.TemplateScopeCompany {
		template, err := s.resolveLogicTemplateBundle(ctx, templateID)
		if err != nil {
			return industrypacks.Outcome{}, err
		}
		if sameDecisionTables(current.Tables, template.Tables) {
			return industrypacks.Outcome{Status: industrypacks.StatusAlreadyPresent}, nil
		}
		return industrypacks.Outcome{Status: industrypacks.StatusSkipped,
			Reason: fmt.Sprintf("the company has its own %s rule, which the pack leaves as it is", current.Title)}, nil
	}
	if _, err := s.InstallLogicTemplate(ctx, templateID); err != nil {
		return industrypacks.Outcome{}, err
	}
	return industrypacks.Outcome{Status: industrypacks.StatusApplied, Reason: "a draft: publish it under Business rules"}, nil
}

// sameDecisionTables reports whether two rules hold the same tables, in order,
// comparing their content as JSON values.
func sameDecisionTables(a, b []decisiontable.DecisionTable) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for i := range a {
		var x, y any
		if json.Unmarshal(a[i].Content, &x) != nil || json.Unmarshal(b[i].Content, &y) != nil || !reflect.DeepEqual(x, y) {
			return false
		}
	}
	return true
}

var _ industrypacks.Installer = (*WorkflowModule)(nil)
