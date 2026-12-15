package execution

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// nodeFailure is a node error raised by the engine. code is one of the
// wftypes.NodeErr* constants and params are the values behind the message, so
// a client can show its own wording.
type nodeFailure struct {
	code    string
	message string
	params  map[string]any
	// notDelivered is the NodeResult flag of a side-effecting node that
	// failed before anything left the process.
	notDelivered bool
}

func (f *nodeFailure) Error() string { return f.message }

// textInputType is the catalog type of an input a node reads as a string.
const textInputType = "string"

// textInputs names the inputs a catalog entry declares as strings.
func textInputs(nodeType nodes.NodeType) map[string]bool {
	text := make(map[string]bool)
	for _, p := range nodeType.Inputs {
		if p.Type == textInputType {
			text[p.Name] = true
		}
	}
	return text
}

// lazyScope builds a node's template context on first use. Most nodes have no
// templates, and building the context means flattening every upstream output.
type lazyScope struct {
	build func() expressions.EvalContext
	ctx   expressions.EvalContext
	built bool
}

func newLazyScope(build func() expressions.EvalContext) *lazyScope {
	return &lazyScope{build: build}
}

func (s *lazyScope) get() expressions.EvalContext {
	if !s.built {
		s.ctx, s.built = s.build(), true
	}
	return s.ctx
}

// resolveWith is resolve (see executor_graph.go) with the template context
// supplied by a function, which is only called when an authored parameter
// contains a template.
func (b inputBindings) resolveWith(scope func() expressions.EvalContext, warnings *nodeWarnings, except ...string) (map[string]any, *nodeFailure) {
	out := make(map[string]any, len(b.parameters)+len(b.bound))
	for name := range b.parameters {
		if slices.Contains(except, name) {
			continue
		}
		resolved, failure := b.resolveConfigured(name, scope, warnings)
		if failure != nil {
			return nil, failure
		}
		out[name] = resolved
	}
	maps.Copy(out, b.bound)
	for _, name := range except {
		delete(out, name)
	}
	return out, nil
}

// resolveConfigured resolves one authored parameter. The result is always a
// copy, so a node that edits its inputs cannot reach back into the workflow
// definition. Text written for an input the node reads as a string stays
// text whatever its template evaluates to. A template that reads a field its
// record does not have resolves to blank and leaves a warning.
func (b inputBindings) resolveConfigured(name string, scope func() expressions.EvalContext, warnings *nodeWarnings) (any, *nodeFailure) {
	value := b.parameters[name]
	var ctx expressions.EvalContext
	if expressions.HasTemplate(value) {
		ctx = scope()
	}
	resolved, missing, err := expressions.Resolve(value, ctx)
	if err == nil {
		warnings.missingFields(name, missing)
		if _, authoredText := value.(string); authoredText && b.text[name] {
			return expressions.FormatValue(resolved), nil
		}
		return resolved, nil
	}
	params := map[string]any{"input": name}
	var templateErr *expressions.TemplateError
	if errors.As(err, &templateErr) {
		params["expression"] = templateErr.Expression
	}
	return nil, &nodeFailure{
		code:    wftypes.NodeErrExpression,
		message: fmt.Sprintf("input %q: %s", name, err),
		params:  params,
	}
}

// maxNodeWarnings bounds the warnings kept on one node record: a per-item
// node repeats the same template for every item.
const maxNodeWarnings = 50

// nodeWarnings collects the warnings of one node execution, each once.
type nodeWarnings struct {
	list []wftypes.NodeWarning
	seen map[wftypes.NodeWarning]bool
}

// missingFields records the fields the templates of one input read that were
// not there. A nil collector discards them.
func (w *nodeWarnings) missingFields(input string, missing []expressions.MissingField) {
	if w == nil {
		return
	}
	for _, field := range missing {
		warning := wftypes.NodeWarning{
			Code: wftypes.WarnMissingField, Input: input, Expression: field.Expression, Path: field.Path,
		}
		if w.seen[warning] || len(w.list) == maxNodeWarnings {
			continue
		}
		if w.seen == nil {
			w.seen = make(map[wftypes.NodeWarning]bool)
		}
		w.seen[warning] = true
		w.list = append(w.list, warning)
	}
}

// sorted returns the warnings in a stable order: inputs are resolved in map
// order, and a record must not differ between two identical runs.
func (w *nodeWarnings) sorted() []wftypes.NodeWarning {
	slices.SortFunc(w.list, func(a, b wftypes.NodeWarning) int {
		return cmp.Or(cmp.Compare(a.Input, b.Input), cmp.Compare(a.Expression, b.Expression), cmp.Compare(a.Path, b.Path))
	})
	return w.list
}

// asConfigured is what a run record shows as the inputs of a node whose
// templates are resolved once per item: the parameters as the author wrote
// them, overlaid with the bound values.
func (b inputBindings) asConfigured() map[string]any {
	out := make(map[string]any, len(b.parameters)+len(b.bound))
	maps.Copy(out, b.parameters)
	maps.Copy(out, b.bound)
	return out
}

// has reports whether the node will receive a value for the named input.
func (b inputBindings) has(name string) bool {
	if _, ok := b.bound[name]; ok {
		return true
	}
	_, ok := b.parameters[name]
	return ok
}
