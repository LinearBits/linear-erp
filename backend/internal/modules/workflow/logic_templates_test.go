package workflow

import (
	"context"
	"errors"
	"testing"
)

func TestListLogicTemplates_IncludesVariants(t *testing.T) {
	s := newUnitService()
	templates, err := s.ListLogicTemplates(t.Context())
	if err != nil {
		t.Fatalf("list templates: %v", err)
	}
	var hasVariant bool
	for _, tpl := range templates {
		if tpl.ID == "variant:pos.checkout.strict" {
			hasVariant = true
			if tpl.LogicKey != "pos.checkout.validate" || !tpl.HasTable {
				t.Fatalf("unexpected variant template: %+v", tpl)
			}
		}
	}
	if !hasVariant {
		t.Fatal("missing the pos.checkout.strict variant")
	}
}

func TestResolveLogicTemplateBundle_Variant(t *testing.T) {
	s := newUnitService()
	bundle, err := s.resolveLogicTemplateBundle(context.Background(), "variant:sales.discount.generous")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Key != "sales.discount_approval" {
		t.Fatalf("unexpected key %q", bundle.Key)
	}
	if len(bundle.Tables) != 1 || len(bundle.Tables[0].Content) == 0 {
		t.Fatal("expected table content")
	}
}

func TestResolveLogicTemplateBundle_GraphVariant(t *testing.T) {
	s := newUnitService()
	bundle, err := s.resolveLogicTemplateBundle(context.Background(), "variant:pricing.resolve.simple")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Key != "pricing.resolve" {
		t.Fatalf("unexpected key %q", bundle.Key)
	}
	if len(bundle.Graph.Nodes) < 3 {
		t.Fatalf("expected graph nodes, got %+v", bundle.Graph)
	}
	if len(bundle.Tables) != 0 {
		t.Fatalf("expected no tables for graph-only variant, got %d", len(bundle.Tables))
	}
}

func TestResolveLogicTemplateBundle_Unknown(t *testing.T) {
	s := newUnitService()
	_, err := s.resolveLogicTemplateBundle(context.Background(), "variant:unknown.template")
	if !errors.Is(err, errNotFound) {
		t.Fatalf("expected errNotFound, got %v", err)
	}
}

func TestResolveLogicTemplateBundle_NewProcurementVariants(t *testing.T) {
	s := newUnitService()
	cases := []struct {
		id  string
		key string
	}{
		{"variant:approval.route.purchase_order_strict", "approval.route"},
		{"variant:promotions.apply.generous", "promotions.apply"},
	}
	for _, tc := range cases {
		bundle, err := s.resolveLogicTemplateBundle(context.Background(), tc.id)
		if err != nil {
			t.Fatalf("%s: %v", tc.id, err)
		}
		if bundle.Key != tc.key || len(bundle.Tables) != 1 {
			t.Fatalf("%s: unexpected bundle %+v", tc.id, bundle)
		}
	}
}
