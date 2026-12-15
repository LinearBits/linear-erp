package execution

import (
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// secretPortType is the port type of a value that must not be shown: the
// output of secret-input, the input of output-secret.
const secretPortType = "secret"

// minScrubbedSecretLength is the shortest secret that is also removed from
// inside other text of the run's records. A shorter value (a PIN, a flag)
// would blank out unrelated numbers and words that merely contain it; it is
// masked wherever it is a whole value.
const minScrubbedSecretLength = 8

// runSecrets keeps what travels through secret-typed ports out of a run's
// records. The port type decides what is secret, not the name of a key:
//
//   - a value on a secret-typed output or input is masked in that node's
//     record, for a node that runs once per item in every item;
//   - an input an edge feeds from a secret-typed output is masked too, whatever
//     the input is called;
//   - the secret itself is removed from every later record of the run in which
//     it shows up again: as a whole value (an input a template filled with it,
//     a display node that echoes it) and, unless it is very short, inside text
//     (a header built from it, an error that quotes it).
//
// Only the record is changed. The node and the nodes after it receive the
// real values, so every masked map is a copy; a caller that answers with a
// node's result reads the real ones from WorkflowExecution.Results.
type runSecrets struct {
	// ports has, per node, the outputs that are secret-typed.
	ports map[string]map[string]bool
	// whole are the secrets seen so far; a value equal to one is masked.
	whole map[string]bool
	// inText are the ones long enough to be removed from inside text too,
	// longest first.
	inText []string
}

func newRunSecrets() *runSecrets {
	return &runSecrets{ports: make(map[string]map[string]bool), whole: make(map[string]bool)}
}

// secretPorts names the ports declared secret by the node's catalog entry or
// on the node itself.
func secretPorts(catalog []nodes.Parameter, own []wftypes.Parameter) map[string]bool {
	var names map[string]bool
	add := func(name, portType string) {
		if portType != secretPortType {
			return
		}
		if names == nil {
			names = make(map[string]bool)
		}
		names[name] = true
	}
	for _, p := range catalog {
		add(p.Name, p.Type)
	}
	for _, p := range own {
		add(p.Name, p.Type)
	}
	return names
}

// recordInputs returns the inputs as a node's record shows them. declared are
// the node's secret-typed inputs; inbound are the edges that feed it.
func (s *runSecrets) recordInputs(inputs map[string]any, declared map[string]bool, inbound []wftypes.Edge) map[string]any {
	secret, own := declared, false
	for _, edge := range inbound {
		if edge.TargetInput == "" || secret[edge.TargetInput] || !s.ports[edge.Source][edge.SourceOutput] {
			continue
		}
		if !own {
			// declared belongs to the caller.
			secret, own = cloneNames(secret), true
		}
		secret[edge.TargetInput] = true
	}
	return s.maskPorts(inputs, secret)
}

// recordOutputs returns the outputs as a node's record shows them and
// remembers which of the node's outputs are secret, for the nodes they feed.
func (s *runSecrets) recordOutputs(nodeID string, outputs map[string]any, declared map[string]bool) map[string]any {
	if len(declared) > 0 {
		s.ports[nodeID] = declared
	}
	return s.maskPorts(outputs, declared)
}

// maskPorts masks the named entries of values, remembers them as secrets and
// scrubs every other entry. It returns values itself when nothing changed.
func (s *runSecrets) maskPorts(values map[string]any, secret map[string]bool) map[string]any {
	shown, _ := s.mask(values, secret)
	return shown
}

// mask is maskPorts that also says whether it changed anything.
func (s *runSecrets) mask(values map[string]any, secret map[string]bool) (map[string]any, bool) {
	s.rememberPorts(values, secret)
	if len(secret) == 0 && len(s.whole) == 0 {
		return values, false
	}
	var masked map[string]any
	set := func(name string, value any) {
		if masked == nil {
			masked = maps.Clone(values)
		}
		masked[name] = value
	}
	for name, value := range values {
		if secret[name] {
			if !blank(value) {
				set(name, redact.Placeholder)
			}
			continue
		}
		if scrubbed, changed := s.scrub(value); changed {
			set(name, scrubbed)
		}
	}
	if masked == nil {
		return values, false
	}
	return masked, true
}

// recordItem returns one item of a per-item node as the node's record shows
// it, and whether that differs from merged, the item overlaid with the
// outputs the node produced for it: outputs on secret-typed ports are masked
// and remembered.
func (s *runSecrets) recordItem(item, outputs, merged map[string]any, secret map[string]bool) (map[string]any, bool) {
	shown, masked := s.mask(outputs, secret)
	if !masked {
		return merged, false
	}
	return mergeItem(item, shown), true
}

func blank(v any) bool {
	return v == nil || v == ""
}

func cloneNames(names map[string]bool) map[string]bool {
	out := make(map[string]bool, len(names)+1)
	for name := range names {
		out[name] = true
	}
	return out
}

// rememberPorts remembers the named entries of values as secrets.
func (s *runSecrets) rememberPorts(values map[string]any, secret map[string]bool) {
	for name := range secret {
		s.remember(values[name])
	}
}

// remember adds what a secret-typed port carried to the values kept out of
// the rest of the run's records: the text itself, or every text inside a
// structured secret (a credential object).
func (s *runSecrets) remember(v any) {
	switch x := v.(type) {
	case string:
		s.rememberText(x)
	case map[string]any:
		for _, item := range x {
			s.remember(item)
		}
	case []any:
		for _, item := range x {
			s.remember(item)
		}
	}
}

func (s *runSecrets) rememberText(text string) {
	if text == "" || s.whole[text] {
		return
	}
	s.whole[text] = true
	if len(text) < minScrubbedSecretLength {
		return
	}
	s.inText = append(s.inText, text)
	// Longest first, so a secret that contains another is replaced whole.
	slices.SortFunc(s.inText, func(a, b string) int { return len(b) - len(a) })
}

// scrubText removes every remembered secret from text.
func (s *runSecrets) scrubText(text string) string {
	if s.whole[text] {
		return redact.Placeholder
	}
	for _, secret := range s.inText {
		if strings.Contains(text, secret) {
			text = strings.ReplaceAll(text, secret, redact.Placeholder)
		}
	}
	return text
}

// scrub returns v with every remembered secret removed and whether that
// changed anything. Containers are copied only along the path that changed.
func (s *runSecrets) scrub(v any) (any, bool) {
	if len(s.whole) == 0 {
		return v, false
	}
	switch x := v.(type) {
	case string:
		scrubbed := s.scrubText(x)
		return scrubbed, scrubbed != x
	case map[string]any:
		var copied map[string]any
		for key, item := range x {
			scrubbed, changed := s.scrub(item)
			if !changed {
				continue
			}
			if copied == nil {
				copied = maps.Clone(x)
			}
			copied[key] = scrubbed
		}
		if copied == nil {
			return x, false
		}
		return copied, true
	case []any:
		var copied []any
		for i, item := range x {
			scrubbed, changed := s.scrub(item)
			if !changed {
				continue
			}
			if copied == nil {
				copied = slices.Clone(x)
			}
			copied[i] = scrubbed
		}
		if copied == nil {
			return x, false
		}
		return copied, true
	default:
		return v, false
	}
}

// scrubItems removes every remembered secret from a node's item records.
func (s *runSecrets) scrubItems(items []wftypes.ExecutionItem) []wftypes.ExecutionItem {
	if len(s.whole) == 0 {
		return items
	}
	var copied []wftypes.ExecutionItem
	for i, item := range items {
		payload, payloadChanged := s.scrub(item.JSON)
		binary, binaryChanged := s.scrub(item.Binary)
		if !payloadChanged && !binaryChanged {
			continue
		}
		if copied == nil {
			copied = slices.Clone(items)
		}
		copied[i].JSON, _ = payload.(map[string]any)
		copied[i].Binary, _ = binary.(map[string]any)
	}
	if copied == nil {
		return items
	}
	return copied
}
