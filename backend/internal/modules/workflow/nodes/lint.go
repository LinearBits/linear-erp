package nodes

import (
	"fmt"
	"slices"
)

// Lint reports what is wrong with a node type's metadata, one sentence per
// problem, and nil for a clean descriptor. The studio builds its palette,
// handles and inspector from this metadata, so a registry test holds every
// registered node to it.
func (nt NodeType) Lint() []string {
	var problems []string
	if nt.ID == "" {
		problems = append(problems, "the id is empty")
	}
	if nt.Type != nt.ID {
		problems = append(problems, fmt.Sprintf("type %q differs from id %q", nt.Type, nt.ID))
	}
	if nt.Name == "" {
		problems = append(problems, "the name is empty")
	}
	if nt.Description == "" {
		problems = append(problems, "the description is empty")
	}
	if nt.Category != "" && !slices.Contains(categories, nt.Category) {
		problems = append(problems, fmt.Sprintf("category %q is not one of the Category constants", nt.Category))
	}
	problems = append(problems, lintPorts("input", nt.Inputs)...)
	problems = append(problems, lintPorts("output", nt.Outputs)...)
	return problems
}

func lintPorts(side string, ports []Parameter) []string {
	var problems []string
	seen := make(map[string]bool, len(ports))
	for i, port := range ports {
		if port.Name == "" {
			problems = append(problems, fmt.Sprintf("%s #%d has no name", side, i+1))
			continue
		}
		if seen[port.Name] {
			problems = append(problems, fmt.Sprintf("%s %q is declared twice", side, port.Name))
		}
		seen[port.Name] = true
		if port.Type == "" {
			problems = append(problems, fmt.Sprintf("%s %q has no type", side, port.Name))
		}
		if port.Description == "" {
			problems = append(problems, fmt.Sprintf("%s %q has no description", side, port.Name))
		}
		if !defaultMatchesType(port) {
			problems = append(problems, fmt.Sprintf("%s %q is a %s but its default is %T", side, port.Name, port.Type, port.Value))
		}
	}
	return problems
}

// defaultMatchesType reports whether a port's default value has the Go type its
// declared scalar type promises. Other port types carry any JSON value.
func defaultMatchesType(port Parameter) bool {
	if port.Value == nil {
		return true
	}
	switch port.Type {
	case "string":
		_, ok := port.Value.(string)
		return ok
	case "boolean":
		_, ok := port.Value.(bool)
		return ok
	case "number":
		if _, isText := port.Value.(string); isText {
			return false
		}
		_, ok := ToNumber(port.Value)
		return ok
	default:
		return true
	}
}
