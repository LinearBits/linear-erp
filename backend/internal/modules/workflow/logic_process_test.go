package workflow

import (
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
)

func TestValidateLogicGraph_ProcessDefaults(t *testing.T) {
	for _, key := range []string{"approval.route", "pos.session.close"} {
		g, ok := platformDefaultGraph(key)
		if !ok {
			t.Fatalf("missing platform graph for %q", key)
		}
		if err := validateLogicGraph(key, &workflowbundle.Bundle{Graph: *g}); err != nil {
			t.Fatalf("%s default graph invalid: %v", key, err)
		}
	}
}

func TestValidateLogicGraph_HybridVariantGraphs(t *testing.T) {
	s := newUnitService()
	cases := []struct {
		key     string
		variant string
	}{
		{"promotions.apply", "variant:promotions.apply.direct"},
		{"loyalty.calculate", "variant:loyalty.calculate.flat"},
	}
	for _, tc := range cases {
		bundle, err := s.resolveLogicTemplateBundle(t.Context(), tc.variant)
		if err != nil {
			t.Fatalf("%s: %v", tc.variant, err)
		}
		if err := validateLogicGraph(tc.key, bundle); err != nil {
			t.Fatalf("%s graph invalid: %v", tc.variant, err)
		}
	}
}

func TestListLogicTemplates_IncludesHybridVariants(t *testing.T) {
	s := newUnitService()
	templates, err := s.ListLogicTemplates(t.Context())
	if err != nil {
		t.Fatalf("list templates: %v", err)
	}
	if len(templates) < len(logicTemplateVariants) {
		t.Fatalf("expected the %d built-in variants, got %d templates", len(logicTemplateVariants), len(templates))
	}
	var foundDirect bool
	for _, tpl := range templates {
		if tpl.ID == "variant:promotions.apply.direct" {
			foundDirect = true
			if !tpl.HasGraph || tpl.HasTable {
				t.Fatalf("unexpected flags: %+v", tpl)
			}
		}
	}
	if !foundDirect {
		t.Fatal("missing promotions direct variant")
	}
}
