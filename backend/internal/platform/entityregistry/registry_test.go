package entityregistry

import (
	"reflect"
	"sync"
	"testing"
)

func TestRegistryMetadataOwnership(t *testing.T) {
	for _, reader := range []struct {
		name string
		read func(*Registry, EntityDefinition) EntityDefinition
	}{
		{"registration input", func(_ *Registry, input EntityDefinition) EntityDefinition { return input }},
		{"Get", func(reg *Registry, _ EntityDefinition) EntityDefinition {
			def, _ := reg.Get("Document")
			return def
		}},
		{"GetAll", func(reg *Registry, _ EntityDefinition) EntityDefinition { return reg.GetAll()[0] }},
		{"GetAPIEntities", func(reg *Registry, _ EntityDefinition) EntityDefinition { return reg.GetAPIEntities()[0] }},
	} {
		t.Run(reader.name, func(t *testing.T) {
			reg := NewRegistry()
			input := EntityDefinition{
				Name:            "Document",
				AllowedStatuses: []string{"draft", "submitted"},
				RequiredFields:  []string{"name"},
				Transitions:     []StatusTransition{{From: "draft", To: "submitted"}},
			}
			reg.Register(input)
			snapshot := reader.read(reg, input)
			snapshot.AllowedStatuses[0] = "tampered"
			snapshot.RequiredFields[0] = "tampered"
			snapshot.Transitions[0].To = "tampered"

			got, ok := reg.Get("Document")
			if !ok || !reflect.DeepEqual(got.AllowedStatuses, []string{"draft", "submitted"}) ||
				!reflect.DeepEqual(got.RequiredFields, []string{"name"}) ||
				!reflect.DeepEqual(got.Transitions, []StatusTransition{{From: "draft", To: "submitted"}}) {
				t.Fatalf("editing caller metadata changed the registry: %+v", got)
			}
		})
	}
}

func TestRegistryPreservesEmptyMetadataNormalization(t *testing.T) {
	for _, input := range []EntityDefinition{
		{Name: "Document"},
		{Name: "Document", AllowedStatuses: []string{}, RequiredFields: []string{}, Transitions: []StatusTransition{}},
	} {
		reg := NewRegistry()
		reg.Register(input)
		want := input
		want.Name = "document"
		want.CanonicalName = input.Name
		want.AllowedStatuses = nil
		want.RequiredFields = nil
		want.Transitions = nil
		got, ok := reg.Get(input.Name)
		if !ok {
			t.Fatal("registered entity missing")
		}
		for _, snapshot := range []EntityDefinition{got, reg.GetAll()[0], reg.GetAPIEntities()[0]} {
			if !reflect.DeepEqual(snapshot, want) {
				t.Fatalf("metadata shape = %#v, want %#v", snapshot, want)
			}
		}
	}
}

func TestRegisterAndGet_normalizesKeys(t *testing.T) {
	Register(EntityDefinition{Name: "PayrollRun", TableName: "payroll_runs"})

	table, ok := GetTableName("PayrollRun")
	if !ok || table != "payroll_runs" {
		t.Fatalf("GetTableName(PayrollRun) = (%q, %v), want (payroll_runs, true)", table, ok)
	}

	table, ok = GetTableName("payroll_run")
	if !ok || table != "payroll_runs" {
		t.Fatalf("GetTableName(payroll_run) = (%q, %v), want (payroll_runs, true)", table, ok)
	}
}

// TestRegisterGet_concurrent exercises the RWMutex under -race.
func TestRegisterGet_concurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			Register(EntityDefinition{Name: "RaceEntity", TableName: "race_entities"})
		}()
		go func() {
			defer wg.Done()
			_, _ = GetTableName("RaceEntity")
		}()
	}
	wg.Wait()
}

func TestRegisterPreservesLifecycleMetadata(t *testing.T) {
	reg := NewRegistry()
	reg.Register(EntityDefinition{
		Name:            "Timesheet",
		CanonicalName:   "Timesheet",
		TableName:       "timesheets",
		ReadOnly:        true,
		AllowedStatuses: []string{"draft", "submitted"},
		DefaultStatus:   "draft",
		RequiredFields:  []string{"name"},
		Transitions:     []StatusTransition{{From: "draft", To: "submitted"}},
	})
	def, ok := reg.Get("Timesheet")
	if !ok {
		t.Fatal("expected Timesheet registered")
	}
	if def.DefaultStatus != "draft" || len(def.AllowedStatuses) != 2 {
		t.Fatalf("lifecycle not preserved: %#v", def)
	}
	payload := SchemaPayload(def)
	if payload["defaultStatus"] != "draft" {
		t.Fatalf("SchemaPayload = %#v", payload)
	}
	if payload["readOnly"] != true {
		t.Fatalf("SchemaPayload readOnly = %#v", payload["readOnly"])
	}
	statuses, _ := payload["allowedStatuses"].([]string)
	if len(statuses) != 2 {
		t.Fatalf("allowedStatuses = %#v", payload["allowedStatuses"])
	}
}

func TestGetAPIEntitiesExcludesInternalMappings(t *testing.T) {
	reg := NewRegistry()
	reg.Register(EntityDefinition{Name: "Product", TableName: "products"})
	reg.Register(EntityDefinition{Name: "WorkflowSecret", TableName: "workflow_secrets", Internal: true})

	entities := reg.GetAPIEntities()
	if len(entities) != 1 || entities[0].Name != "product" {
		t.Fatalf("GetAPIEntities() = %#v", entities)
	}
	if _, ok := reg.GetTableName("WorkflowSecret"); !ok {
		t.Fatal("internal mapping must remain available to repositories")
	}
}

func TestGetTableRef_AndQualifiedTableName(t *testing.T) {
	reg := NewRegistry()
	reg.Register(EntityDefinition{Name: "Sale", Schema: "commerce", TableName: "sales"})
	reg.Register(EntityDefinition{Name: "Tenant", TableName: "tenants"})

	schema, table, ok := reg.GetTableRef("Sale")
	if !ok || schema != "commerce" || table != "sales" {
		t.Fatalf("GetTableRef(Sale) = (%q, %q, %v)", schema, table, ok)
	}
	def, _ := reg.Get("Sale")
	if got := def.QualifiedTableName(); got != "commerce.sales" {
		t.Fatalf("QualifiedTableName = %q, want commerce.sales", got)
	}
	if payload := SchemaPayload(def); payload["schema"] != "commerce" {
		t.Fatalf("SchemaPayload schema = %#v, want commerce", payload["schema"])
	}

	defTenant, _ := reg.Get("Tenant")
	if got := defTenant.QualifiedTableName(); got != "tenants" {
		t.Fatalf("QualifiedTableName(Tenant) = %q, want tenants", got)
	}
}
