package catalog

import (
	"encoding/json"
	"testing"
)

func TestIsCustomLogicKey(t *testing.T) {
	valid := []string{
		"custom.a",
		"custom.shipping_tier",
		"custom.lead-score.v2",
		"custom.tier_1",
	}
	for _, k := range valid {
		if !IsCustomLogicKey(k) {
			t.Errorf("expected %q to be a valid custom logic key", k)
		}
	}

	invalid := []string{
		"",
		"custom.",
		"custom..foo",
		"custom.foo..bar",
		"custom.-bad",
		"custom.bad-",
		"custom.bad.",
		"custom.UpperCase",
		"custom.has space",
		"custom.a/b",
		"pricing.resolve",
		"custom_without_dot",
	}
	for _, k := range invalid {
		if IsCustomLogicKey(k) {
			t.Errorf("expected %q to be rejected as a custom logic key", k)
		}
	}
}

func TestCustomEntryAndHumanize(t *testing.T) {
	if got := HumanizeCustomLogicKey("custom.shipping_tier-v2"); got != "Shipping tier v2" {
		t.Fatalf("HumanizeCustomLogicKey = %q, want %q", got, "Shipping tier v2")
	}
	entry := EntryOrCustomByKey("custom.vip_routing")
	if entry == nil {
		t.Fatal("expected non-nil entry for custom key")
	}
	if entry.Module != CustomLogicModule || entry.Kind != "logic" || entry.Representation != "table" {
		t.Fatalf("unexpected custom entry: %+v", entry)
	}
	if entry.Title != "Vip routing" {
		t.Fatalf("unexpected default title: %q", entry.Title)
	}
	if EntryOrCustomByKey("pricing.resolve") == nil {
		t.Fatal("expected built-in key to still resolve")
	}
	if EntryOrCustomByKey("unknown.key") != nil {
		t.Fatal("expected unknown non-custom key to return nil")
	}
}

func TestExtractJDMColumnsAndSchemas(t *testing.T) {
	jdm := json.RawMessage(`{
		"nodes": [
			{"id": "in", "type": "inputNode"},
			{"id": "dt", "type": "decisionTableNode", "content": {
				"hitPolicy": "first",
				"inputs": [
					{"id": "i1", "field": "weight_kg", "name": "Weight (kg)"},
					{"id": "i2", "field": "zone", "name": "Zone"}
				],
				"outputs": [
					{"id": "o1", "field": "carrier", "name": "Carrier"},
					{"id": "o2", "field": "rate", "name": "Rate"}
				],
				"rules": []
			}},
			{"id": "out", "type": "outputNode"}
		],
		"edges": []
	}`)

	inputs, outputs := ExtractJDMColumns(jdm)
	if len(inputs) != 2 || inputs[0].Field != "weight_kg" || inputs[1].Field != "zone" {
		t.Fatalf("unexpected inputs: %+v", inputs)
	}
	if len(outputs) != 2 || outputs[0].Field != "carrier" || outputs[1].Field != "rate" {
		t.Fatalf("unexpected outputs: %+v", outputs)
	}

	inSchema, outSchema := ExtractJDMSchemas(jdm)
	if len(inSchema) == 0 || len(outSchema) == 0 {
		t.Fatalf("expected non-empty inferred schemas, got in=%q out=%q", inSchema, outSchema)
	}
	var parsed map[string]any
	if err := json.Unmarshal(inSchema, &parsed); err != nil {
		t.Fatalf("invalid input schema JSON: %v", err)
	}
	props, ok := parsed["properties"].(map[string]any)
	if !ok || props["weight_kg"] == nil || props["zone"] == nil {
		t.Fatalf("missing expected properties in inferred schema: %s", inSchema)
	}
}
