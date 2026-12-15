package templateengine

import (
	"context"
	"fmt"

	"github.com/aymerick/raymond"
	"github.com/aymerick/raymond/ast"
	"github.com/aymerick/raymond/parser"
)

// HandlebarsEngine implements Engine using the raymond Handlebars library.
type HandlebarsEngine struct {
	partials *PartialRegistry
}

// NewHandlebarsEngine creates a new HandlebarsEngine, registers all custom
// helpers, and attaches the given partial registry.
func NewHandlebarsEngine(partials *PartialRegistry) *HandlebarsEngine {
	e := &HandlebarsEngine{partials: partials}
	RegisterHelpers()
	return e
}

// Render renders with extra (e.g. company) partials layered over the
// registry's; an extra partial replaces a registry one of the same name.
// Content and partials with unescaped output are refused.
func (e *HandlebarsEngine) Render(_ context.Context, content string, vars map[string]any, extra map[string]string) (string, error) {
	if err := checkEscaped(content); err != nil {
		return "", err
	}
	tpl, err := raymond.Parse(content)
	if err != nil {
		return "", fmt.Errorf("handlebars parse error: %w", err)
	}

	all := map[string]string{}
	if e.partials != nil {
		for name, partial := range e.partials.All() {
			all[name] = partial
		}
	}
	for name, partial := range extra {
		if err := checkEscaped(partial); err != nil {
			return "", fmt.Errorf("partial %q: %w", name, err)
		}
		all[name] = partial
	}
	if err := checkPartialCycles(content, all); err != nil {
		return "", err
	}
	for name, partial := range all {
		parsed, pErr := raymond.Parse(partial)
		if pErr != nil {
			return "", fmt.Errorf("handlebars partial %q parse error: %w", name, pErr)
		}
		tpl.RegisterPartialTemplate(name, parsed)
	}

	out, err := tpl.Exec(vars)
	if err != nil {
		return "", fmt.Errorf("handlebars render error: %w", err)
	}
	return out, nil
}

// checkPartialCycles refuses content that reaches a partial which includes
// itself, directly or through other partials. raymond has no depth limit: it
// would recurse until the process dies of a stack overflow, which recover
// cannot catch.
func checkPartialCycles(content string, partials map[string]string) error {
	const visiting, done = 1, 2
	state := make(map[string]int, len(partials))
	var visit func(name string) error
	visit = func(name string) error {
		src, ok := partials[name]
		if !ok || state[name] == done {
			return nil // an unknown partial fails in Exec with raymond's own error
		}
		if state[name] == visiting {
			return fmt.Errorf("partial %q includes itself", name)
		}
		state[name] = visiting
		calls, computed, err := partialCalls(src)
		if err != nil {
			return fmt.Errorf("handlebars partial %q parse error: %w", name, err)
		}
		if computed {
			return fmt.Errorf("partial %q calls a partial by a computed name; call it by name", name)
		}
		for _, next := range calls {
			if err := visit(next); err != nil {
				return err
			}
		}
		state[name] = done
		return nil
	}

	calls, computed, err := partialCalls(content)
	if err != nil {
		return fmt.Errorf("handlebars parse error: %w", err)
	}
	if computed {
		// The name is only known while rendering, so any partial can be reached.
		calls = calls[:0]
		for name := range partials {
			calls = append(calls, name)
		}
	}
	for _, name := range calls {
		if err := visit(name); err != nil {
			return err
		}
	}
	return nil
}

// partialCalls lists the partials src calls by name; computed reports a call
// whose name is a sub-expression ({{> (helper ...)}}).
func partialCalls(src string) (names []string, computed bool, err error) {
	program, err := parser.Parse(src)
	if err != nil {
		return nil, false, err
	}
	var walk func(p *ast.Program)
	walk = func(p *ast.Program) {
		if p == nil {
			return
		}
		for _, node := range p.Body {
			switch n := node.(type) {
			case *ast.BlockStatement:
				walk(n.Program)
				walk(n.Inverse)
			case *ast.PartialStatement:
				if name, ok := ast.HelperNameStr(n.Name); ok {
					names = append(names, name)
				} else {
					computed = true
				}
			}
		}
	}
	walk(program)
	return names, computed, nil
}

// Validate checks the Handlebars syntax and refuses unescaped output.
func (e *HandlebarsEngine) Validate(content string) error {
	if err := checkEscaped(content); err != nil {
		return err
	}
	if _, err := raymond.Parse(content); err != nil {
		return fmt.Errorf("handlebars syntax error: %w", err)
	}
	return nil
}
