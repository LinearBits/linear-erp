package decision_table

import (
	"encoding/json"
	"strings"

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
	Edges []struct {
		SourceID string `json:"sourceId"`
		TargetID string `json:"targetId"`
	} `json:"edges"`
}

type jdmNode struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Name    string          `json:"name"`
	Content json.RawMessage `json:"content"`
}

type jdmTableContent struct {
	HitPolicy   string           `json:"hitPolicy"`
	PassThrough bool             `json:"passThrough"`
	Inputs      []jdmField       `json:"inputs"`
	Outputs     []jdmField       `json:"outputs"`
	Rules       []map[string]any `json:"rules"`
}

type jdmField struct {
	ID    string `json:"id"`
	Field string `json:"field"`
	Name  string `json:"name"`
}

const (
	jdmDecisionTableNode = "decisionTableNode"
	jdmInputNode         = "inputNode"
	jdmOutputNode        = "outputNode"
	hitPolicyFirst       = "first"
	hitPolicyCollect     = "collect"
)

// decisionTables returns the decision-table nodes of a JDM document.
func decisionTables(jdm []byte) []jdmTable {
	var doc jdmDocument
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return nil
	}
	types := make(map[string]string, len(doc.Nodes))
	for _, node := range doc.Nodes {
		types[node.ID] = node.Type
	}
	afterStep, beforeStep := map[string]bool{}, map[string]bool{}
	for _, edge := range doc.Edges {
		if types[edge.SourceID] != jdmInputNode {
			afterStep[edge.TargetID] = true
		}
		if types[edge.TargetID] != jdmOutputNode {
			beforeStep[edge.SourceID] = true
		}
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
		tables = append(tables, jdmTable{
			Name: node.Name, AfterStep: afterStep[node.ID], BeforeStep: beforeStep[node.ID], jdmTableContent: content,
		})
	}
	return tables
}

type jdmTable struct {
	Name string
	// AfterStep and BeforeStep report other steps of the document around the
	// table: it then reads what they produced, or feeds them instead of
	// giving the rule's result.
	AfterStep, BeforeStep bool
	jdmTableContent
}

// Row is a row of a decision table as it is written: its conditions and its
// answers by the field they are about, without the empty ones.
type Row struct {
	Table  string
	Number int
	// AfterStep marks a row that is reached through another step, which may have
	// sent only some of the cases here.
	AfterStep  bool
	Conditions map[string]string
	Answers    map[string]string
}

// Rows lists the rows of every table of a decision document, in order.
func Rows(jdm []byte) []Row {
	var rows []Row
	for _, table := range decisionTables(jdm) {
		for i, rule := range table.Rules {
			rows = append(rows, Row{
				Table: table.Name, Number: i + 1, AfterStep: table.AfterStep,
				Conditions: writtenCells(table.Inputs, rule), Answers: writtenCells(table.Outputs, rule),
			})
		}
	}
	return rows
}

func writtenCells(columns []jdmField, rule map[string]any) map[string]string {
	cells := make(map[string]string, len(columns))
	for _, column := range columns {
		if text := cellText(rule[column.ID]); text != "" {
			cells[strings.TrimSpace(column.Field)] = text
		}
	}
	return cells
}
