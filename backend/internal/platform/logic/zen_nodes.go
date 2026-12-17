package logic

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ErrJDMNodeNotAllowed is returned for a decision document holding a node the
// platform does not run.
var ErrJDMNodeNotAllowed = errors.New("decision document holds a node type that is not allowed")

// allowedJDMNodeTypes are the graph nodes a decision document may hold. A
// functionNode runs JavaScript in the API process with the engine's http
// module, which reaches any address (internal services, cloud metadata) and
// can sign requests with the host's cloud credentials. customNode and
// decisionNode need a handler or loader the engine is never given.
var allowedJDMNodeTypes = map[string]bool{
	"inputNode":         true,
	"outputNode":        true,
	"decisionTableNode": true,
	"expressionNode":    true,
	"switchNode":        true,
}

// checkJDMDocument refuses a document holding a node outside
// allowedJDMNodeTypes or an expression checkZenIntervals refuses. Keys are
// matched exactly, as the engine matches them: a struct decode would also
// accept "Type" or "NODES".
func checkJDMDocument(jdm []byte) error {
	_, err := parseAndCheckJDMDocument(jdm)
	return err
}

// parseAndCheckJDMDocument validates jdm like checkJDMDocument and returns
// each node's id -> type map in the same pass so callers tracing executions
// do not unmarshal the document twice.
func parseAndCheckJDMDocument(jdm []byte) (map[string]string, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return nil, fmt.Errorf("decision document is not a JSON object: %w", err)
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, fmt.Errorf("decision document nodes are not a list of objects: %w", err)
		}
	}
	types := make(map[string]string, len(nodes))
	for i, node := range nodes {
		var nodeType string
		if err := json.Unmarshal(node["type"], &nodeType); err != nil {
			return nil, fmt.Errorf("decision document node %d has no type", i)
		}
		if !allowedJDMNodeTypes[nodeType] {
			return nil, fmt.Errorf("%w: %q", ErrJDMNodeNotAllowed, nodeType)
		}
		if rawID := node["id"]; len(rawID) > 0 {
			var id string
			if json.Unmarshal(rawID, &id) == nil && id != "" {
				types[id] = nodeType
			}
		}
		var content any
		if raw := node["content"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &content); err != nil {
				return nil, fmt.Errorf("decision document node %d content is not JSON: %w", i, err)
			}
		}
		if err := checkContentExpressions(content); err != nil {
			return nil, err
		}
	}
	return types, nil
}

// checkContentExpressions checks every string of a node's content: rule
// cells, expressions, switch conditions and column fields are all evaluated.
func checkContentExpressions(value any) error {
	switch v := value.(type) {
	case string:
		return checkZenIntervals(v)
	case map[string]any:
		for _, item := range v {
			if err := checkContentExpressions(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := checkContentExpressions(item); err != nil {
				return err
			}
		}
	}
	return nil
}
