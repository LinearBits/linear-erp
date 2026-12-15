package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func TestColumnsToJSONSchemaRequiresBusinessColumnsWithoutDefaults(t *testing.T) {
	schema := columnsToJSONSchema("workorderoperation", []columnMeta{
		{Name: "id", DataType: "text"},
		{Name: "tenant_id", DataType: "uuid"},
		{Name: "company_id", DataType: "text"},
		{Name: "created_at", DataType: "timestamp with time zone"},
		{Name: "work_order_id", DataType: "text"},
		{Name: "status", DataType: "text", HasDefault: true},
		{Name: "notes", DataType: "text", Nullable: true},
	})

	required, ok := schema["required"].([]string)
	if !ok {
		t.Fatalf("required = %#v", schema["required"])
	}
	if !slices.Equal(required, []string{"id", "work_order_id"}) {
		t.Fatalf("required = %v", required)
	}
}

func TestColumnsToJSONSchemaEmitsDatabaseFormats(t *testing.T) {
	schema := columnsToJSONSchema("example", []columnMeta{
		{Name: "id", DataType: "uuid"},
		{Name: "effective_date", DataType: "date", Nullable: true},
		{Name: "created_at", DataType: "timestamp with time zone", Nullable: true},
	})
	properties := schema["properties"].(map[string]any)
	if got := properties["id"].(map[string]any)["format"]; got != "uuid" {
		t.Fatalf("id format = %v", got)
	}
	if got := properties["effective_date"].(map[string]any)["format"]; got != "date" {
		t.Fatalf("effective_date format = %v", got)
	}
	if got := properties["created_at"].(map[string]any)["format"]; got != "date-time" {
		t.Fatalf("created_at format = %v", got)
	}
}

func TestColumnsToJSONSchemaEmitsArbitraryJSONValues(t *testing.T) {
	schema := columnsToJSONSchema("example", []columnMeta{
		{Name: "id", DataType: "uuid"},
		{Name: "raw_payload", DataType: "jsonb", Nullable: true},
	})
	properties := schema["properties"].(map[string]any)
	rawPayload := properties["raw_payload"].(map[string]any)
	if len(rawPayload) != 0 {
		t.Fatalf("raw_payload schema = %#v, want unconstrained JSON value", rawPayload)
	}
}

func TestRegisteredTableColumnsRejectsMissingTable(t *testing.T) {
	_, err := registeredTableColumns("LoyaltyReward", "loyalty_rewards", map[string][]columnMeta{})
	if err == nil {
		t.Fatal("expected missing registered table error")
	}
}

func TestDefinitionToJSONSchemaIncludesManifestContract(t *testing.T) {
	schema, err := definitionToJSONSchema(entityregistry.EntityDefinition{
		Name:            "reward",
		TableName:       "rewards",
		RequiredFields:  []string{"name"},
		AllowedStatuses: []string{"available", "redeemed"},
		DefaultStatus:   "available",
	}, []columnMeta{
		{Name: "id", DataType: "text"},
		{Name: "name", DataType: "text", Nullable: true},
		{Name: "status", DataType: "text", HasDefault: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if required := schema["required"].([]string); !slices.Equal(required, []string{"id", "name"}) {
		t.Fatalf("required = %v", required)
	}
	status := schema["properties"].(map[string]any)["status"].(map[string]any)
	if got := status["default"]; got != "available" {
		t.Fatalf("status default = %v", got)
	}
}

func TestDefinitionToJSONSchemaRejectsMissingRequiredColumn(t *testing.T) {
	_, err := definitionToJSONSchema(entityregistry.EntityDefinition{
		Name: "reward", TableName: "rewards", RequiredFields: []string{"name"},
	}, []columnMeta{{Name: "id", DataType: "text"}})
	if err == nil {
		t.Fatal("expected missing required column error")
	}
}

func TestAttachReferenceEntitiesAddsPublicEntityReference(t *testing.T) {
	cols := attachReferenceEntities([]columnMeta{{Name: "purchase_order_id", RefTable: "purchase_orders"}}, map[string]string{
		"purchase_orders": "purchaseorder",
	})
	if cols[0].RefEntity != "purchaseorder" {
		t.Fatalf("RefEntity = %q", cols[0].RefEntity)
	}
	schema := columnsToJSONSchema("item", cols)
	property := schema["properties"].(map[string]any)["purchase_order_id"].(map[string]any)
	if property["x-ref-entity"] != "purchaseorder" {
		t.Fatalf("x-ref-entity = %v", property["x-ref-entity"])
	}
}

func TestLoadColumnsSQLRestrictsReferencesToTargetID(t *testing.T) {
	if !strings.Contains(loadColumnsSQL, "JOIN pg_attribute target_column") ||
		!strings.Contains(loadColumnsSQL, "target_column.attname = 'id'") {
		t.Fatal("loadColumnsSQL must join target attributes and reject composite FK pairs that do not target id")
	}
}

func TestAppendColumnMetaDeduplicatesSourceColumns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first columnMeta
		last  columnMeta
	}{
		{
			name:  "direct then blank",
			first: columnMeta{Name: "company_id", DataType: "text", Nullable: true, RefTable: "companies"},
			last:  columnMeta{Name: "company_id", DataType: "text", Nullable: true},
		},
		{
			name:  "blank then direct",
			first: columnMeta{Name: "company_id", DataType: "text", Nullable: true},
			last:  columnMeta{Name: "company_id", DataType: "text", Nullable: true, RefTable: "companies"},
		},
		{
			name:  "identical direct references",
			first: columnMeta{Name: "company_id", DataType: "text", Nullable: true, RefTable: "companies"},
			last:  columnMeta{Name: "company_id", DataType: "text", Nullable: true, RefTable: "companies"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			columnsByTable := map[string][]columnMeta{}
			if err := appendColumnMeta(columnsByTable, "appointments", tc.first); err != nil {
				t.Fatal(err)
			}
			if err := appendColumnMeta(columnsByTable, "appointments", tc.last); err != nil {
				t.Fatal(err)
			}
			if got := columnsByTable["appointments"]; len(got) != 1 || got[0].RefTable != "companies" {
				t.Fatalf("company_id metadata = %#v, want one companies.id reference", got)
			}
		})
	}
}

func TestAppendColumnMetaRejectsConflictingIDReferencesInEitherOrder(t *testing.T) {
	for _, refs := range [][2]string{{"companies", "employees"}, {"employees", "companies"}} {
		columnsByTable := map[string][]columnMeta{}
		if err := appendColumnMeta(columnsByTable, "appointments", columnMeta{Name: "company_id", RefTable: refs[0]}); err != nil {
			t.Fatal(err)
		}
		err := appendColumnMeta(columnsByTable, "appointments", columnMeta{Name: "company_id", RefTable: refs[1]})
		if err == nil || !strings.Contains(err.Error(), "ambiguous entity reference") {
			t.Fatalf("conflicting references %v returned %v", refs, err)
		}
	}
}
