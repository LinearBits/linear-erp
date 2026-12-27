package logic

import (
	"encoding/json"
	"slices"
	"strings"
)

// Reference is a name a decision document uses, and where.
type Reference struct {
	// Name is the dotted path as written: customer.tier.
	Name string
	// Step is the name of the step it stands in, Row the 1-based row of a
	// table, 0 for a column or a step that has none.
	Step string
	Row  int
}

// Names is what a decision document takes from its input and gives back.
type Names struct {
	// Reads are the names read from the document's input.
	Reads []Reference
	// Lost are names read in a step that they do not reach: a step before it
	// hands on its own results only. The engine reads nothing there, and a row
	// that asks about nothing never matches.
	Lost []Reference
	// Answers are the fields the last steps put into the answer.
	Answers []Reference
	// Apart are the steps that no arrow leads to from the input. The engine
	// never comes to them, so what they say is not the document's.
	Apart []string
	// Open marks a document that takes its input apart in a way that is not
	// followed here (a loop over a list, the whole of $root): it may read any
	// field.
	Open bool
}

type jdmDoc struct {
	Nodes []jdmStep `json:"nodes"`
	Edges []struct {
		Source string `json:"sourceId"`
		Target string `json:"targetId"`
	} `json:"edges"`
}

type jdmStep struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content struct {
		PassThrough   bool             `json:"passThrough"`
		InputField    string           `json:"inputField"`
		OutputPath    string           `json:"outputPath"`
		ExecutionMode string           `json:"executionMode"`
		Inputs        []jdmColumn      `json:"inputs"`
		Outputs       []jdmColumn      `json:"outputs"`
		Rules         []map[string]any `json:"rules"`
		Expressions   []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"expressions"`
		Statements []struct {
			Condition string `json:"condition"`
		} `json:"statements"`
	} `json:"content"`
}

type jdmColumn struct {
	ID    string `json:"id"`
	Field string `json:"field"`
}

// reach is what a step can read: the document's input, and what the steps
// before it produced.
type reach struct {
	input bool
	made  map[string]bool
}

// DocumentNames reads the names a decision document uses. It follows the steps
// the way the engine hands values on: a table or a calculation gives the next
// step its results only, unless it passes its input through.
func DocumentNames(jdm []byte) (Names, error) {
	var doc jdmDoc
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return Names{}, err
	}
	steps := make(map[string]*jdmStep, len(doc.Nodes))
	for i := range doc.Nodes {
		steps[doc.Nodes[i].ID] = &doc.Nodes[i]
	}
	before, after := map[string][]string{}, map[string][]string{}
	for _, edge := range doc.Edges {
		before[edge.Target] = append(before[edge.Target], edge.Source)
		after[edge.Source] = append(after[edge.Source], edge.Target)
	}
	walk := nameWalk{steps: steps, before: before, given: map[string]*reach{}}
	asked := askedSteps(doc.Nodes, after)
	for i := range doc.Nodes {
		step := &doc.Nodes[i]
		if !asked[step.ID] {
			if step.Type != "outputNode" {
				walk.names.Apart = append(walk.names.Apart, step.Name)
			}
			continue
		}
		walk.read(step, walk.reaching(step.ID, nil))
		last := !slices.ContainsFunc(after[step.ID], func(id string) bool {
			return steps[id] != nil && steps[id].Type != "outputNode"
		})
		if last {
			walk.names.Answers = append(walk.names.Answers, answersOf(step)...)
		}
	}
	return walk.names, nil
}

// askedSteps are the steps an evaluation can come to.
func askedSteps(nodes []jdmStep, after map[string][]string) map[string]bool {
	asked := map[string]bool{}
	var next []string
	for _, step := range nodes {
		if step.Type == "inputNode" {
			next = append(next, step.ID)
		}
	}
	for len(next) > 0 {
		id := next[len(next)-1]
		next = next[:len(next)-1]
		if !asked[id] {
			asked[id] = true
			next = append(next, after[id]...)
		}
	}
	return asked
}

type nameWalk struct {
	steps  map[string]*jdmStep
	before map[string][]string
	given  map[string]*reach
	names  Names
}

// reaching is what the steps before id hand it.
func (w *nameWalk) reaching(id string, path []string) reach {
	out := reach{made: map[string]bool{}}
	for _, source := range w.before[id] {
		if slices.Contains(path, source) || w.steps[source] == nil {
			continue
		}
		handed := w.handedOn(w.steps[source], append(path, id))
		out.input = out.input || handed.input
		for name := range handed.made {
			out.made[name] = true
		}
	}
	return out
}

func (w *nameWalk) handedOn(step *jdmStep, path []string) reach {
	if known := w.given[step.ID]; known != nil {
		return *known
	}
	out := reach{made: map[string]bool{}}
	switch step.Type {
	case "inputNode":
		out.input = true
	case "switchNode":
		out = w.reaching(step.ID, path)
	default:
		if step.Content.PassThrough {
			out = w.reaching(step.ID, path)
		}
		for _, answer := range answersOf(step) {
			root, _, _ := strings.Cut(answer.Name, ".")
			out.made[root] = true
		}
	}
	w.given[step.ID] = &out
	return out
}

func answersOf(step *jdmStep) []Reference {
	prefix := ""
	if path := strings.TrimSpace(step.Content.OutputPath); path != "" {
		prefix = path + "."
	}
	var out []Reference
	for _, column := range step.Content.Outputs {
		if field := strings.TrimSpace(column.Field); field != "" {
			out = append(out, Reference{Name: prefix + field, Step: step.Name})
		}
	}
	for _, expression := range step.Content.Expressions {
		if key := strings.TrimSpace(expression.Key); key != "" {
			out = append(out, Reference{Name: prefix + key, Step: step.Name})
		}
	}
	return out
}

// read notes every name the step's own expressions use.
func (w *nameWalk) read(step *jdmStep, from reach) {
	content := &step.Content
	if content.ExecutionMode == "loop" || strings.TrimSpace(content.InputField) != "" {
		// Its expressions are about the items of a list, or a part of the input.
		w.expression(step, 0, content.InputField, from)
		w.names.Open = true
		return
	}
	for _, column := range content.Inputs {
		w.expression(step, 0, column.Field, from)
	}
	for i, rule := range content.Rules {
		for _, column := range slices.Concat(content.Inputs, content.Outputs) {
			if cell, ok := rule[column.ID].(string); ok {
				w.expression(step, i+1, cell, from)
			}
		}
	}
	for _, expression := range content.Expressions {
		w.expression(step, 0, expression.Value, from)
	}
	for _, statement := range content.Statements {
		w.expression(step, 0, statement.Condition, from)
	}
}

func (w *nameWalk) expression(step *jdmStep, row int, source string, from reach) {
	for _, name := range pathsIn(source) {
		root, inside, _ := strings.Cut(name, ".")
		at := Reference{Name: name, Step: step.Name, Row: row}
		switch {
		case root == "$root" && inside == "":
			w.names.Open = true
		case root == "$root":
			at.Name = inside
			w.names.Reads = append(w.names.Reads, at)
		case strings.HasPrefix(root, "$"), from.made[root]:
		case from.input:
			w.names.Reads = append(w.names.Reads, at)
		default:
			w.names.Lost = append(w.names.Lost, at)
		}
	}
}

// local is a name an expression gives a value itself: the line of
// some(lines as line, line.qty > 5), known until its bracket closes, and the x
// of x = 5; x + 1.
type local struct {
	name  string
	depth int
}

// pathsIn lists the dotted names an expression reads. The name of a function,
// a key of an object, a name the expression makes itself and what follows a
// closure's # are none.
func pathsIn(expression string) []string {
	tokens := lexZen(expression)
	kind := func(i int) byte {
		if i < 0 || i >= len(tokens) {
			return 0
		}
		return tokens[i].kind
	}
	var paths []string
	var open []byte
	var locals []local
	for i := 0; i < len(tokens); i++ {
		switch tokens[i].kind {
		case '(', '[', '{':
			open = append(open, tokens[i].kind)
			continue
		case ')', ']', '}':
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
			locals = slices.DeleteFunc(locals, func(known local) bool { return known.depth > len(open) })
			continue
		case 'i':
		default:
			continue
		}
		name := tokens[i].text
		if name == "as" && kind(i+1) == 'i' && slices.Contains([]byte{'i', ')', ']', '}'}, kind(i-1)) {
			i++
			locals = append(locals, local{tokens[i].text, len(open)})
			continue
		}
		objectKey := kind(i+1) == ':' && (kind(i-1) == '{' || kind(i-1) == ',') && len(open) > 0 && open[len(open)-1] == '{'
		if kind(i-1) == '.' || kind(i+1) == '(' || zenKeywords[name] || strings.HasPrefix(name, "#") || name == "$" || objectKey {
			continue
		}
		path := []string{name}
		for {
			part, taken := insideAt(tokens, i+1)
			if taken == 0 {
				break
			}
			path = append(path, part)
			i += taken
		}
		if kind(i+1) == '=' && kind(i+2) != '=' {
			locals = append(locals, local{name, 0})
		}
		if !slices.ContainsFunc(locals, func(known local) bool { return known.name == name }) {
			paths = append(paths, strings.Join(path, "."))
		}
	}
	return paths
}

// insideAt is the field a path goes on with at token i, .tier or ['tier'], and
// the number of tokens that say so, 0 when it ends there.
func insideAt(tokens []zenToken, i int) (part string, taken int) {
	if i+1 < len(tokens) && tokens[i].kind == '.' && tokens[i+1].kind == 'i' {
		return tokens[i+1].text, 2
	}
	if i+2 >= len(tokens) || tokens[i].kind != '[' || tokens[i+1].kind != 's' || tokens[i+2].kind != ']' {
		return "", 0
	}
	named := TextsIn(tokens[i+1].text)
	if len(named) != 1 || strings.ContainsAny(named[0], ". ") {
		return "", 0
	}
	return named[0], 3
}

// TextsIn lists the texts written out in an expression: draft and sent for
// "'draft', 'sent'".
func TextsIn(expression string) []string {
	var out []string
	for _, token := range lexZen(expression) {
		if token.kind == 's' && len(token.text) > 1 && token.text[0] != '`' && token.text[0] == token.text[len(token.text)-1] {
			out = append(out, token.text[1:len(token.text)-1])
		}
	}
	return out
}

// DocumentTexts lists the texts written out in a decision document's
// conditions, calculations and answers.
func DocumentTexts(jdm []byte) ([]string, error) {
	var doc jdmDoc
	if err := json.Unmarshal(jdm, &doc); err != nil {
		return nil, err
	}
	var out []string
	add := func(expression string) {
		for _, written := range TextsIn(expression) {
			if !slices.Contains(out, written) {
				out = append(out, written)
			}
		}
	}
	for _, step := range doc.Nodes {
		for _, rule := range step.Content.Rules {
			for _, column := range slices.Concat(step.Content.Inputs, step.Content.Outputs) {
				cell, _ := rule[column.ID].(string)
				add(cell)
			}
		}
		for _, expression := range step.Content.Expressions {
			add(expression.Value)
		}
		for _, statement := range step.Content.Statements {
			add(statement.Condition)
		}
	}
	return out, nil
}
