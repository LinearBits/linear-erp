package decision_table

import (
	"encoding/json"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// emptyJDM is the document stored when a table is created without content.
const emptyJDM = `{"nodes":[],"edges":[]}`

// MarshalDecisionTableContent returns content as JDM bytes; a table sent
// without content starts empty. Content that is not JSON is a validation error.
func MarshalDecisionTableContent(content json.RawMessage) ([]byte, error) {
	if len(content) == 0 {
		return []byte(emptyJDM), nil
	}
	if !json.Valid(content) {
		return nil, apperr.Validation("decision table content is not valid JSON")
	}
	return content, nil
}

// ValidateJDM checks that content is a decision document the engine can load.
// A document the engine rejects is the author's mistake, so it is reported as
// a validation error carrying the engine's message.
func ValidateJDM(content []byte) error {
	if len(content) == 0 {
		return apperr.Validation("decision table content is empty")
	}
	if err := plogic.NewZen().ValidateJDM(content); err != nil {
		return apperr.Validation("decision table is not a valid decision document: " + err.Error())
	}
	return nil
}

// jdmDocument mirrors the part of a JDM document the lint reads.
type jdmDocument struct {
	Nodes []jdmNode `json:"nodes"`
}

type jdmNode struct {
	Type    string          `json:"type"`
	Name    string          `json:"name"`
	Content json.RawMessage `json:"content"`
}

type jdmTableContent struct {
	HitPolicy string           `json:"hitPolicy"`
	Inputs    []jdmField       `json:"inputs"`
	Outputs   []jdmField       `json:"outputs"`
	Rules     []map[string]any `json:"rules"`
}

type jdmField struct {
	ID    string `json:"id"`
	Field string `json:"field"`
	Name  string `json:"name"`
}

const (
	jdmDecisionTableNode = "decisionTableNode"
	hitPolicyFirst       = "first"
	hitPolicyCollect     = "collect"
)

// decisionTables returns the decision-table nodes of a JDM document.
func decisionTables(jdm []byte) []jdmTable {
	var doc jdmDocument
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return nil
	}
	var tables []jdmTable
	for _, node := range doc.Nodes {
		if node.Type != jdmDecisionTableNode {
			continue
		}
		var content jdmTableContent
		if err := json.Unmarshal(node.Content, &content); err != nil {
			continue
		}
		if content.HitPolicy == "" {
			content.HitPolicy = hitPolicyFirst
		}
		tables = append(tables, jdmTable{Name: node.Name, jdmTableContent: content})
	}
	return tables
}

type jdmTable struct {
	Name string
	jdmTableContent
}
