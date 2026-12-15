package industrypacks

import "testing"

// The embedded catalog is whole: every pack names bundles that exist, of a
// kind a module installs, and each bundle carries what its kind needs.
func TestCatalog(t *testing.T) {
	c := All()
	if c.Package != "@linearbits/industry-packs" || c.Version == "" || len(c.Packs) == 0 {
		t.Fatalf("catalog %s@%s with %d packs", c.Package, c.Version, len(c.Packs))
	}
	for _, p := range c.Packs {
		if got, ok := c.Pack(p.ID); !ok || got.Name != p.Name {
			t.Fatalf("pack %s not found by id", p.ID)
		}
		if len(p.RequiredModules) == 0 || len(p.BundleIDs) == 0 {
			t.Fatalf("pack %s has no apps or bundles", p.ID)
		}
		for _, id := range p.BundleIDs {
			if _, ok := c.Bundle(id); !ok {
				t.Fatalf("pack %s names missing bundle %s", p.ID, id)
			}
		}
	}
	for _, b := range c.Bundles {
		switch b.Kind {
		case KindReceiptTemplate:
			if b.Receipt == nil {
				t.Fatalf("%s has no receipt", b.ID)
			}
		case KindWorkflow:
			if b.Template == "" {
				t.Fatalf("%s names no template", b.ID)
			}
		case KindLogic:
			if b.Template == "" || b.LogicKey == "" {
				t.Fatalf("%s names no template or rule", b.ID)
			}
		default:
			t.Fatalf("%s has unknown kind %s", b.ID, b.Kind)
		}
	}
	if _, ok := c.Pack("pack.unknown"); ok {
		t.Fatal("an unknown pack was found")
	}
}
