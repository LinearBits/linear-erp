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
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return fmt.Errorf("decision document is not a JSON object: %w", err)
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return fmt.Errorf("decision document nodes are not a list of objects: %w", err)
		}
	}
	for i, node := range nodes {
		var nodeType string
		if err := json.Unmarshal(node["type"], &nodeType); err != nil {
			return fmt.Errorf("decision document node %d has no type", i)
		}
		if !allowedJDMNodeTypes[nodeType] {
			return fmt.Errorf("%w: %q", ErrJDMNodeNotAllowed, nodeType)
		}
		var content any
		if raw := node["content"]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &content); err != nil {
				return fmt.Errorf("decision document node %d content is not JSON: %w", i, err)
			}
		}
		if err := checkContentExpressions(content); err != nil {
			return err
		}
	}
	return nil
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
