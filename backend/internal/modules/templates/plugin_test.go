package templates

import "testing"

func TestTemplatesManifest_DeclaresReadOnlyTemplatePartial(t *testing.T) {
	for _, entity := range templatesManifest.Entities {
		if entity.Name != "templatepartial" {
			continue
		}
		if entity.Table != "template_partials" {
			t.Fatalf("templatepartial table = %q, want template_partials", entity.Table)
		}
		if !entity.ReadOnly {
			t.Fatal("templatepartial generic writes must stay disabled; a template save writes the partial")
		}
		return
	}
	t.Fatal("templatepartial entity missing from templates manifest")
}
