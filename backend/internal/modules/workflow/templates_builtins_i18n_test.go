package workflow

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

var templateVariable = regexp.MustCompile(`\{\{[^}]*\}\}|\[\[[a-z_]+\]\]`)

func variablesOf(text string) []string {
	found := templateVariable.FindAllString(text, -1)
	sort.Strings(found)
	return found
}

// Every text of every built-in template has its Arabic, and the Arabic names
// the same variables as the English: a template installed in Arabic must fill
// in the same record fields.
func TestBuiltinTemplatesAreWrittenInArabic(t *testing.T) {
	var missing []string
	for _, spec := range builtinTemplateSpecs() {
		tpl := templateSource(spec)
		for _, text := range templateTexts(&tpl) {
			arabic, ok := builtinArabicText(text)
			if !ok || strings.TrimSpace(arabic) == "" {
				if !slices.Contains(missing, text) {
					missing = append(missing, text)
				}
				continue
			}
			if !slices.Equal(variablesOf(text), variablesOf(arabic)) {
				t.Errorf("%s: the Arabic of %q names other variables or settings: %v, want %v", tpl.ID, text, variablesOf(arabic), variablesOf(text))
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("%d template texts have no Arabic in builtinTemplateTextsAr:\n%s", len(missing), strings.Join(missing, "\n"))
	}
}

// An Arabic install changes what people read and nothing the engine reads.
func TestLocalizedTemplateKeepsTheGraph(t *testing.T) {
	tpl := builtinTemplateByID("erp-low-stock-alert")
	if tpl == nil {
		t.Fatal("the low-stock template is gone")
	}
	arabic := localizedTemplate(tpl, "ar-EG")
	if arabic == tpl || arabic.Nodes[0].Name == tpl.Nodes[0].Name {
		t.Fatalf("an Arabic install must translate the step names, got %q", arabic.Nodes[0].Name)
	}
	if len(arabic.Nodes) != len(tpl.Nodes) || len(arabic.Edges) != len(tpl.Edges) || arabic.ID != tpl.ID || arabic.Trigger != tpl.Trigger {
		t.Fatal("the steps, the wiring and the trigger are the same in every language")
	}
	for i, node := range arabic.Nodes {
		original := tpl.Nodes[i]
		if node.ID != original.ID || node.Type != original.Type {
			t.Fatalf("step %d changed its id or type", i)
		}
		for j, input := range node.Inputs {
			if templateTextInputs[input.Name] {
				continue
			}
			if input.Value != original.Inputs[j].Value {
				if _, isMap := input.Value.(map[string]any); !isMap {
					t.Fatalf("step %s input %s is not text and must not change: %v", node.ID, input.Name, input.Value)
				}
			}
		}
	}
	// The built-in itself is shared by every install: it must stay English.
	if again := builtinTemplateByID("erp-low-stock-alert"); again.Nodes[0].Name != tpl.Nodes[0].Name || tpl.Nodes[0].Name != "When stock runs low" {
		t.Fatalf("translating a copy changed the built-in: %q", again.Nodes[0].Name)
	}
	if english := localizedTemplate(tpl, "en"); english != tpl {
		t.Fatal("English installs the template as written")
	}
	if french := localizedTemplate(tpl, "fr"); french != tpl {
		t.Fatal("a language the built-ins are not written in installs the English one")
	}
}
