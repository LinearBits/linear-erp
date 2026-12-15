package expressions

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// TemplateError reports a {{ }} expression that could not be compiled or
// evaluated. Expression is the text between the braces.
type TemplateError struct {
	Expression string
	Err        error
}

func (e *TemplateError) Error() string {
	return fmt.Sprintf("expression {{ %s }}: %s", e.Expression, ConciseError(e.Err))
}

func (e *TemplateError) Unwrap() error { return e.Err }

var (
	errUnclosedTemplate = errors.New("the template is missing its closing }}")
	errEmptyTemplate    = errors.New("the template is empty")
	errNonFiniteResult  = errors.New("the result is not a finite number")
)

// ConciseError keeps the first line of a CEL error and drops the source
// position and the caret diagram, which mean nothing in a run record or next
// to a field of the canvas.
func ConciseError(err error) string {
	msg := err.Error()
	for _, prefix := range []string{"cel compile: ", "cel eval: ", "cel program: "} {
		msg = strings.TrimPrefix(msg, prefix)
	}
	msg, _, _ = strings.Cut(msg, "\n")
	if strings.HasPrefix(msg, "ERROR: ") {
		if _, rest, found := strings.Cut(msg, ": "); found {
			// "<input>:1:7: message" follows the ERROR: prefix.
			if parts := strings.SplitN(rest, ": ", 2); len(parts) == 2 && strings.HasPrefix(parts[0], "<input>") {
				rest = parts[1]
			}
			msg = rest
		}
	}
	return strings.TrimSuffix(strings.TrimSpace(msg), " (in container '')")
}

// templatePart is one piece of a template string: literal text, or the
// expression between a pair of {{ }}.
type templatePart struct {
	text       string
	expression bool
}

// parseTemplate splits s into literal text and expressions.
func parseTemplate(s string) ([]templatePart, error) {
	var parts []templatePart
	for pos := 0; pos < len(s); {
		rel := strings.Index(s[pos:], "{{")
		if rel < 0 {
			parts = append(parts, templatePart{text: s[pos:]})
			break
		}
		open := pos + rel
		if open > pos {
			parts = append(parts, templatePart{text: s[pos:open]})
		}
		end := templateClose(s, open+2)
		if end < 0 {
			return nil, &TemplateError{Expression: strings.TrimSpace(s[open+2:]), Err: errUnclosedTemplate}
		}
		expr := strings.TrimSpace(s[open+2 : end])
		if expr == "" {
			return nil, &TemplateError{Err: errEmptyTemplate}
		}
		parts = append(parts, templatePart{text: expr, expression: true})
		pos = end + 2
	}
	return parts, nil
}

// templateClose returns the index of the }} that closes a template whose
// expression starts at start, skipping braces inside string literals and map
// literals. It returns -1 when the template is not closed.
func templateClose(s string, start int) int {
	depth := 0
	for i := start; i+1 < len(s); i++ {
		switch s[i] {
		case '\'', '"':
			i = expressionQuoteEnd(s, i) - 1
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			} else if s[i+1] == '}' {
				return i
			}
		}
	}
	return -1
}

// soleExpression returns the expression of a template that consists of exactly
// one {{ }} with nothing but whitespace around it.
func soleExpression(parts []templatePart) (string, bool) {
	expr, found := "", false
	for _, part := range parts {
		switch {
		case part.expression && found:
			return "", false
		case part.expression:
			expr, found = part.text, true
		case strings.TrimSpace(part.text) != "":
			return "", false
		}
	}
	return expr, found
}

// ResolveTemplate resolves the {{ }} templates in one author-written string.
// A string that is exactly one template keeps the native type of its result
// (number, bool, object, array, null); in any other string each result is
// rendered with FormatValue.
//
// An expression that reads a field its record does not have resolves to
// blank (null on its own, nothing inside text) and is returned as a
// MissingField for the caller to record: records leave empty fields out, so
// that is data, not a mistake in the template. Everything else that can go
// wrong (a syntax error, an unknown variable, a function that fails, an
// unclosed or empty template) is a *TemplateError; a broken template is never
// replaced by its raw text. The inspector preview and a run both go through
// this function.
func ResolveTemplate(s string, ctx EvalContext) (any, []MissingField, error) {
	if !strings.Contains(s, "{{") {
		return s, nil, nil
	}
	parts, err := parseTemplate(s)
	if err != nil {
		return nil, nil, err
	}
	eval, err := DefaultEvaluator()
	if err != nil {
		return nil, nil, err
	}
	ctx = ctx.prepare()
	var missing []MissingField
	if expr, sole := soleExpression(parts); sole {
		result, err := evalTemplateExpression(eval, expr, ctx, &missing)
		return result, missing, err
	}
	var out strings.Builder
	out.Grow(len(s))
	for _, part := range parts {
		if !part.expression {
			out.WriteString(part.text)
			continue
		}
		result, err := evalTemplateExpression(eval, part.text, ctx, &missing)
		if err != nil {
			return nil, nil, err
		}
		out.WriteString(FormatValue(result))
	}
	return out.String(), missing, nil
}

// evalTemplateExpression evaluates one expression of a template. A missing
// field makes the result blank and is appended to missing.
func evalTemplateExpression(eval *Evaluator, expr string, ctx EvalContext, missing *[]MissingField) (any, error) {
	result, absent, err := eval.EvalLenient(expr, ctx)
	if err != nil {
		return nil, &TemplateError{Expression: expr, Err: err}
	}
	if absent != nil {
		*missing = append(*missing, *absent)
		return nil, nil
	}
	if nonFinite(result) {
		return nil, &TemplateError{Expression: expr, Err: errNonFiniteResult}
	}
	return result, nil
}

// Resolve resolves the templates inside an author-written value: a string, or
// the strings nested in objects and arrays, and returns the fields those
// templates read that were not there (see ResolveTemplate). The input is never
// modified, and a container of strings ([]string, map[string]string) stays
// one. Only values the workflow author configured may be passed here; data
// produced by a node or received from a trigger must not be, because text
// inside it would be evaluated as an expression.
func Resolve(v any, ctx EvalContext) (any, []MissingField, error) {
	var missing []MissingField
	resolved, err := resolveValue(v, ctx, &missing)
	if err != nil {
		return nil, nil, err
	}
	return resolved, missing, nil
}

func resolveValue(v any, ctx EvalContext, missing *[]MissingField) (any, error) {
	switch x := v.(type) {
	case string:
		return resolveText(x, ctx, missing)
	case map[string]any:
		return resolveObject(x, ctx, missing)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			resolved, err := resolveValue(item, ctx, missing)
			if err != nil {
				return nil, err
			}
			out[i] = resolved
		}
		return out, nil
	case []map[string]any:
		out := make([]map[string]any, len(x))
		for i, item := range x {
			resolved, err := resolveObject(item, ctx, missing)
			if err != nil {
				return nil, err
			}
			out[i] = resolved
		}
		return out, nil
	case []string:
		out := make([]string, len(x))
		for i, item := range x {
			resolved, err := resolveText(item, ctx, missing)
			if err != nil {
				return nil, err
			}
			out[i] = FormatValue(resolved)
		}
		return out, nil
	case map[string]string:
		out := make(map[string]string, len(x))
		for k, item := range x {
			resolved, err := resolveText(item, ctx, missing)
			if err != nil {
				return nil, err
			}
			out[k] = FormatValue(resolved)
		}
		return out, nil
	default:
		return v, nil
	}
}

func resolveText(s string, ctx EvalContext, missing *[]MissingField) (any, error) {
	resolved, absent, err := ResolveTemplate(s, ctx)
	*missing = append(*missing, absent...)
	return resolved, err
}

func resolveObject(in map[string]any, ctx EvalContext, missing *[]MissingField) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for k, v := range in {
		resolved, err := resolveValue(v, ctx, missing)
		if err != nil {
			return nil, err
		}
		out[k] = resolved
	}
	return out, nil
}

// HasTemplate reports whether v contains a {{ anywhere a template is resolved.
func HasTemplate(v any) bool {
	found := false
	walkStrings(v, func(s string) {
		found = found || strings.Contains(s, "{{")
	})
	return found
}

// CheckTemplates compiles every template in an author-written value without
// evaluating it and returns the ones that can never run: a syntax error, an
// unknown variable or function, an empty or unclosed template.
func CheckTemplates(v any) []*TemplateError {
	eval, err := DefaultEvaluator()
	if err != nil {
		return []*TemplateError{{Err: err}}
	}
	var problems []*TemplateError
	walkStrings(v, func(s string) {
		if !strings.Contains(s, "{{") {
			return
		}
		parts, err := parseTemplate(s)
		if err != nil {
			var templateErr *TemplateError
			if errors.As(err, &templateErr) {
				problems = append(problems, templateErr)
			}
			return
		}
		for _, part := range parts {
			if !part.expression {
				continue
			}
			if err := eval.Compile(part.text); err != nil {
				problems = append(problems, &TemplateError{Expression: part.text, Err: err})
			}
		}
	})
	return problems
}

// nodeReference matches node["id"], node['id'] and node.id in an expression.
var nodeReference = regexp.MustCompile(`(?:^|[^\w$.])node\s*(?:\[\s*["']([^"']+)["']\s*\]|\.([A-Za-z_][A-Za-z0-9_-]*))`)

// TemplateNodeRefs lists the steps the templates in v read by id (node["n1"]),
// each with the expression that reads it.
func TemplateNodeRefs(v any) []NodeRef {
	var refs []NodeRef
	walkStrings(v, func(s string) {
		if !strings.Contains(s, "{{") {
			return
		}
		parts, err := parseTemplate(s)
		if err != nil {
			return
		}
		for _, part := range parts {
			if !part.expression {
				continue
			}
			for _, m := range nodeReference.FindAllStringSubmatch(part.text, -1) {
				id := m[1]
				if id == "" {
					id = m[2]
				}
				refs = append(refs, NodeRef{NodeID: id, Expression: part.text})
			}
		}
	})
	return refs
}

// NodeRef is a template's read of another step's outputs.
type NodeRef struct {
	NodeID     string
	Expression string
}

// walkStrings visits every string Resolve would resolve inside v.
func walkStrings(v any, visit func(string)) {
	switch x := v.(type) {
	case string:
		visit(x)
	case map[string]any:
		for _, item := range x {
			walkStrings(item, visit)
		}
	case []any:
		for _, item := range x {
			walkStrings(item, visit)
		}
	case []map[string]any:
		for _, item := range x {
			walkStrings(item, visit)
		}
	case []string:
		for _, item := range x {
			visit(item)
		}
	case map[string]string:
		for _, item := range x {
			visit(item)
		}
	}
}

// FlattenOutputs merges per-node output maps into a single $json context.
// Without execution order, the lowest node ID wins bare-key collisions.
// Prefer FlattenOutputsOrdered when topological execution order is available.
func FlattenOutputs(outputs map[string]map[string]any) map[string]any {
	flat := make(map[string]any)
	nodeIDs := make([]string, 0, len(outputs))
	for nodeID := range outputs {
		nodeIDs = append(nodeIDs, nodeID)
	}
	sort.Strings(nodeIDs)
	for _, nodeID := range nodeIDs {
		nodeOut := outputs[nodeID]
		for k, v := range nodeOut {
			if _, exists := flat[k]; !exists {
				flat[k] = v
			}
		}
	}
	for _, nodeID := range nodeIDs {
		for k, v := range outputs[nodeID] {
			flat[nodeID+"."+k] = v
		}
	}
	return flat
}

// FlattenOutputsOrdered merges per-node output maps in the given topological
// execution order so that bare key collisions ($json.key when two nodes both
// emit a key with the same name) are resolved deterministically: the most
// recently executed node's value wins (later IDs in order overwrite earlier ones).
// nodeIDs must contain every key present in outputs; unknown IDs are skipped.
func FlattenOutputsOrdered(outputs map[string]map[string]any, nodeIDs []string) map[string]any {
	flat := make(map[string]any, len(outputs)*4)
	for _, nodeID := range nodeIDs {
		nodeOut, ok := outputs[nodeID]
		if !ok {
			continue
		}
		for k, v := range nodeOut {
			// Overwrite: later nodes in topological order take precedence.
			flat[k] = v
		}
	}
	for _, nodeID := range nodeIDs {
		for k, v := range outputs[nodeID] {
			flat[nodeID+"."+k] = v
		}
	}
	return flat
}

// MergeItemContext returns a copy of ctx with item bindings applied.
func MergeItemContext(ctx EvalContext, item map[string]any, itemIndex int) EvalContext {
	out := ctx
	if ctx.prepared {
		item = normalizedMap(item)
	}
	jsonCtx := make(map[string]any, len(ctx.JSON)+len(item)+1)
	for k, v := range ctx.JSON {
		jsonCtx[k] = v
	}
	jsonCtx["item"] = item
	for k, v := range item {
		jsonCtx[k] = v
	}
	out.JSON = jsonCtx
	out.Item = item
	out.ItemIndex = itemIndex
	return out
}
