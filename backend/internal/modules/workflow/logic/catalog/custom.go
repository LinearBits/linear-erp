package catalog

import (
	"encoding/json"
	"regexp"
	"strings"
)

// CustomLogicPrefix namespaces standalone company-defined decision tables so
// they share the governed revision lifecycle (draft -> lint -> publish ->
// immutable snapshot -> rollback) without colliding with built-in ERP rules.
const (
	CustomLogicPrefix = "custom."
	CustomLogicModule = "custom"
)

var customSlugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9._-]{0,61}[a-z0-9])?$`)

// IsCustomLogicKey reports whether key is a valid standalone custom table key
// ("custom.<slug>").
func IsCustomLogicKey(key string) bool {
	if !strings.HasPrefix(key, CustomLogicPrefix) {
		return false
	}
	slug := strings.TrimPrefix(key, CustomLogicPrefix)
	if slug == "" || strings.Contains(slug, "..") {
		return false
	}
	return customSlugPattern.MatchString(slug)
}

// HumanizeCustomLogicKey converts "custom.shipping_tier" into "Shipping tier".
func HumanizeCustomLogicKey(key string) string {
	slug := strings.TrimPrefix(key, CustomLogicPrefix)
	replacer := strings.NewReplacer("_", " ", "-", " ", ".", " ")
	words := strings.Fields(replacer.Replace(slug))
	if len(words) == 0 {
		return key
	}
	first := words[0]
	words[0] = strings.ToUpper(first[:1]) + first[1:]
	return strings.Join(words, " ")
}

// CustomEntryForKey constructs a synthetic catalog Entry for a valid custom
// table key. Returns nil if key is not a valid custom key.
func CustomEntryForKey(key, title, description string) *Entry {
	if !IsCustomLogicKey(key) {
		return nil
	}
	t := strings.TrimSpace(title)
	if t == "" {
		t = HumanizeCustomLogicKey(key)
	}
	d := strings.TrimSpace(description)
	if d == "" {
		d = "Custom company decision table"
	}
	return &Entry{
		Key:            key,
		Title:          t,
		Description:    d,
		Module:         CustomLogicModule,
		Kind:           "logic",
		Representation: "table",
		Source:         "company",
		Hook:           &Hook{When: "When a workflow asks it"},
	}
}

// EntryOrCustomByKey returns the built-in catalog Entry for key, or the Entry
// of a rule the company makes itself (see CompanyEntryForKey). Returns nil
// otherwise.
func EntryOrCustomByKey(key string) *Entry {
	if entry := EntryByKey(key); entry != nil {
		return entry
	}
	return CompanyEntryForKey(key, "", "")
}

// ColumnMeta describes an input or output column extracted from a JDM decision
// table document.
type ColumnMeta struct {
	Field string `json:"field"`
	Name  string `json:"name,omitempty"`
}

// ExtractJDMColumns parses the first decisionTableNode in jdm and returns its
// non-empty input and output columns in declaration order.
func ExtractJDMColumns(jdm json.RawMessage) (inputs []ColumnMeta, outputs []ColumnMeta) {
	inputs = []ColumnMeta{}
	outputs = []ColumnMeta{}
	if len(jdm) == 0 {
		return inputs, outputs
	}
	var doc struct {
		Nodes []struct {
			Type    string          `json:"type"`
			Content json.RawMessage `json:"content"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return inputs, outputs
	}
	for _, n := range doc.Nodes {
		if n.Type != "decisionTableNode" || len(n.Content) == 0 {
			continue
		}
		var content struct {
			Inputs []struct {
				Field string `json:"field"`
				Name  string `json:"name"`
			} `json:"inputs"`
			Outputs []struct {
				Field string `json:"field"`
				Name  string `json:"name"`
			} `json:"outputs"`
		}
		if err := json.Unmarshal(n.Content, &content); err != nil {
			continue
		}
		seenIn := make(map[string]bool, len(content.Inputs))
		for _, col := range content.Inputs {
			f := strings.TrimSpace(col.Field)
			if f == "" || seenIn[f] {
				continue
			}
			seenIn[f] = true
			inputs = append(inputs, ColumnMeta{Field: f, Name: strings.TrimSpace(col.Name)})
		}
		seenOut := make(map[string]bool, len(content.Outputs))
		for _, col := range content.Outputs {
			f := strings.TrimSpace(col.Field)
			if f == "" || seenOut[f] {
				continue
			}
			seenOut[f] = true
			outputs = append(outputs, ColumnMeta{Field: f, Name: strings.TrimSpace(col.Name)})
		}
		return inputs, outputs
	}
	return inputs, outputs
}

// ExtractJDMSchemas derives permissive JSON Schema objects describing the input
// and output columns of a JDM decision table so UIs (Logic Studio scenario test
// and Workflow Designer branch hints) know its fields without constraining
// author-chosen value types.
func ExtractJDMSchemas(jdm json.RawMessage) (inputSchema, outputSchema json.RawMessage) {
	inputs, outputs := ExtractJDMColumns(jdm)
	return columnsToSchema(inputs), columnsToSchema(outputs)
}

func columnsToSchema(cols []ColumnMeta) json.RawMessage {
	if len(cols) == 0 {
		return nil
	}
	props := make(map[string]map[string]any, len(cols))
	for _, col := range cols {
		prop := map[string]any{}
		if col.Name != "" {
			prop["title"] = col.Name
		}
		props[col.Field] = prop
	}
	raw, err := json.Marshal(map[string]any{
		"type":       "object",
		"properties": props,
	})
	if err != nil {
		return nil
	}
	return raw
}
