package nodes

import (
	"strings"
	"testing"
)

type stubNode struct{ label string }

func (stubNode) Execute(NodeContext) (NodeResult, error) { return NodeResult{}, nil }

func stubFactory(label string) NodeFactory {
	return func() ExecutableNode { return stubNode{label: label} }
}

// Register used to overwrite an earlier registration of the same id, so two
// packages could claim one node type and the last init() to run won silently.
func TestRegistryRejectsDuplicateIDs(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NodeType{ID: "sum", Name: "First"}, stubFactory("first")); err != nil {
		t.Fatalf("first registration: %v", err)
	}
	err := reg.Register(NodeType{ID: "sum", Name: "Second"}, stubFactory("second"))
	if err == nil || !strings.Contains(err.Error(), `"sum"`) || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("duplicate registration error = %v", err)
	}
	if nt, _ := reg.Lookup("sum"); nt.Name != "First" {
		t.Fatalf("the duplicate replaced the first registration: %+v", nt)
	}
	node, _ := reg.Create("sum")
	if node.(stubNode).label != "first" {
		t.Fatal("the duplicate replaced the first factory")
	}
	if len(reg.Types()) != 1 {
		t.Fatalf("Types() lists %d entries, want 1", len(reg.Types()))
	}
}

func TestRegistryRejectsUnusableRegistrations(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NodeType{Name: "Nameless"}, stubFactory("x")); err == nil || !strings.Contains(err.Error(), "id is empty") {
		t.Fatalf("empty id error = %v", err)
	}
	if err := reg.Register(NodeType{ID: "x"}, nil); err == nil || !strings.Contains(err.Error(), "factory is nil") {
		t.Fatalf("nil factory error = %v", err)
	}
	// Seventeen media nodes once published a "type" (image, audio, ...) that was
	// not their id; a client that stored it got "unknown node type" back.
	if err := reg.Register(NodeType{ID: "image-input", Type: "image"}, stubFactory("x")); err == nil || !strings.Contains(err.Error(), `its type is "image"`) {
		t.Fatalf("id/type mismatch error = %v", err)
	}
	if len(reg.Types()) != 0 {
		t.Fatal("a rejected registration was stored")
	}
}

func TestRegistryStoresIDAndTypeTogether(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NodeType{ID: "by-id"}, stubFactory("a")); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(NodeType{Type: "by-type"}, stubFactory("b")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"by-id", "by-type"} {
		nt, ok := reg.Lookup(id)
		if !ok || nt.ID != id || nt.Type != id {
			t.Errorf("Lookup(%q) = %+v, %v; want id and type both %q", id, nt, ok, id)
		}
	}
}

func TestRegistryAliases(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(NodeType{ID: "conditional-fork", Name: "Conditional Fork"}, stubFactory("fork")); err != nil {
		t.Fatal(err)
	}
	if err := reg.Alias("logic:conditional-fork", "conditional-fork"); err != nil {
		t.Fatalf("Alias: %v", err)
	}
	nt, ok := reg.Lookup("logic:conditional-fork")
	if !ok || nt.ID != "conditional-fork" {
		t.Fatalf("Lookup through an alias = %+v, %v", nt, ok)
	}
	node, ok := reg.Create("logic:conditional-fork")
	if !ok || node.(stubNode).label != "fork" {
		t.Fatalf("Create through an alias = %#v, %v", node, ok)
	}
	if types := reg.Types(); len(types) != 1 || types[0].ID != "conditional-fork" {
		t.Fatalf("an alias must not be listed: %+v", types)
	}

	for name, call := range map[string]func() error{
		"unknown target":   func() error { return reg.Alias("x", "missing") },
		"empty alias":      func() error { return reg.Alias("", "conditional-fork") },
		"alias taken":      func() error { return reg.Alias("logic:conditional-fork", "conditional-fork") },
		"alias is a node":  func() error { return reg.Alias("conditional-fork", "conditional-fork") },
		"node id is alias": func() error { return reg.Register(NodeType{ID: "logic:conditional-fork"}, stubFactory("y")) },
	} {
		if err := call(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestRegistryCreatesOnlyRegisteredNodes(t *testing.T) {
	reg := NewRegistry()
	if _, ok := reg.Create("custom:anything"); ok {
		t.Fatal("a custom: id was created; tenant plugin nodes are gone")
	}
	if _, ok := reg.Create("unknown"); ok {
		t.Fatal("an unknown id was created")
	}
}

func TestMustRegisterPanicsOnADuplicate(t *testing.T) {
	const id = "registry-test-must-register"
	reg := NewRegistry()
	reg.MustRegister(NodeType{ID: id}, stubFactory("a"))
	defer func() {
		if recover() == nil {
			t.Fatal("MustRegister accepted a duplicate id")
		}
	}()
	reg.MustRegister(NodeType{ID: id}, stubFactory("b"))
}

func TestLint(t *testing.T) {
	clean := NodeType{
		ID: "addition", Type: "addition", Name: "Addition", Description: "Adds two numbers",
		Category: CategoryLogic,
		Inputs: []Parameter{
			{Name: "a", Type: "number", Description: "First", Required: true},
			{Name: "b", Type: "number", Description: "Second", Value: 1},
			{Name: "label", Type: "string", Description: "Label", Value: ""},
			{Name: "strict", Type: "boolean", Description: "Strict", Value: false},
			{Name: "extra", Type: "json", Description: "Anything", Value: map[string]any{}},
		},
		Outputs: []Parameter{{Name: "result", Type: "number", Description: "The sum"}},
	}
	if problems := clean.Lint(); len(problems) != 0 {
		t.Fatalf("a clean descriptor was reported: %v", problems)
	}

	broken := NodeType{
		ID: "image-input", Type: "image", Category: "Widgets",
		Inputs: []Parameter{
			{Name: "value", Type: "number", Description: "x", Value: "5"},
			{Name: "value", Type: "string", Description: "x", Value: 5},
			{Name: "", Type: "string"},
			{Name: "flag", Type: "boolean", Value: "true"},
			{Name: "untyped", Description: "x"},
		},
		Outputs: []Parameter{{Name: "out", Type: "string"}, {Name: "out", Type: "string", Description: "x"}},
	}
	problems := strings.Join(broken.Lint(), "\n")
	for _, want := range []string{
		`type "image" differs from id "image-input"`,
		"the name is empty",
		"the description is empty",
		`category "Widgets" is not one of the Category constants`,
		`input "value" is a number but its default is string`,
		`input "value" is declared twice`,
		`input "value" is a string but its default is int`,
		"input #3 has no name",
		`input "flag" has no description`,
		`input "flag" is a boolean but its default is string`,
		`input "untyped" has no type`,
		`output "out" has no description`,
		`output "out" is declared twice`,
	} {
		if !strings.Contains(problems, want) {
			t.Errorf("Lint did not report: %s\n%s", want, problems)
		}
	}
}

func TestCategoriesAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, category := range Categories() {
		if category == "" || seen[category] {
			t.Fatalf("category %q is empty or listed twice", category)
		}
		seen[category] = true
	}
	list := Categories()
	list[0] = "changed"
	if Categories()[0] == "changed" {
		t.Fatal("Categories must return a copy")
	}
}
