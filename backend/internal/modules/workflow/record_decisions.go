package workflow

import (
	"bytes"
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// RuleAnswer is an answer of a built-in rule under the name people read.
type RuleAnswer struct {
	Field string `json:"field"`
	Title string `json:"title"`
	Value any    `json:"value"`
}

// decisionAnswer is what a stored decision answered, without what nobody asked
// the rule for.
func decisionAnswer(logicKey string, output map[string]any) map[string]any {
	if rulehooks.Is(logicKey) {
		return rulehooks.Answer(output)
	}
	entry := LogicCatalogEntryByKey(logicKey)
	if entry == nil {
		return nil
	}
	answer := map[string]any{}
	for _, field := range titledFields(entry.OutputSchema) {
		if value := output[field.name]; !saysNothing(value) {
			answer[field.name] = value
		}
	}
	return answer
}

// recordFieldsIn are the fields of the record an answer speaks of: those a rule
// of the company fills in, and every figure of a built-in rule, which goes by
// the name the record has for it.
func recordFieldsIn(logicKey string, answer map[string]any) map[string]any {
	if rulehooks.Is(logicKey) {
		return rulehooks.Filled(answer)
	}
	return answer
}

// titledAnswers lists the answers of a built-in rule in the order the rule
// names them, nil for a rule on a record or an action.
func titledAnswers(logicKey string, answer map[string]any) []RuleAnswer {
	entry := LogicCatalogEntryByKey(logicKey)
	if entry == nil {
		return nil
	}
	var titled []RuleAnswer
	for _, field := range titledFields(entry.OutputSchema) {
		if value, ok := answer[field.name]; ok {
			titled = append(titled, RuleAnswer{Field: field.name, Title: field.title, Value: value})
		}
	}
	return titled
}

type titledField struct{ name, title string }

// titledFields are the fields a schema describes, in its order.
func titledFields(schema json.RawMessage) []titledField {
	var described struct {
		Properties json.RawMessage `json:"properties"`
	}
	if json.Unmarshal(schema, &described) != nil {
		return nil
	}
	reader := json.NewDecoder(bytes.NewReader(described.Properties))
	if _, err := reader.Token(); err != nil {
		return nil
	}
	var fields []titledField
	for reader.More() {
		name, err := reader.Token()
		if err != nil {
			return nil
		}
		var field struct {
			Title string `json:"title"`
		}
		if reader.Decode(&field) != nil {
			return nil
		}
		fields = append(fields, titledField{name.(string), field.Title})
	}
	return fields
}

func saysNothing(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}
