// Canvas Studio read-only aggregators. Builds the node and trigger catalog
// the studio's contract fixture is generated from, by aggregating the node
// registry, the logic catalog and the ERP event catalog.

package canvas

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// LogicCatalogEntry describes a built-in or tenant logic domain in the canvas palette.
type LogicCatalogEntry struct {
	Key            string          `json:"key"`
	Title          string          `json:"title"`
	Description    string          `json:"description"`
	Module         string          `json:"module"`
	Kind           string          `json:"kind"`
	Representation string          `json:"representation"`
	Status         string          `json:"status,omitempty"`
	Source         string          `json:"source,omitempty"`
	Published      bool            `json:"published"`
	Tags           []string        `json:"tags,omitempty"`
	InputSchema    json.RawMessage `json:"inputSchema,omitempty"`
	OutputSchema   json.RawMessage `json:"outputSchema,omitempty"`
}

// PortSpec is a typed input/output handle on a node catalog entry.
type PortSpec struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Repeated    bool   `json:"repeated,omitempty"`
}

// NodeCatalogEntry describes one registered node for the Studio palette.
// Category is a key, not display text: the category the node type declares
// (trigger, logic, flow, erp, integration). Kind is derived from it:
// trigger, decision_table, logic or action.
type NodeCatalogEntry struct {
	Key          string     `json:"key"`
	Kind         string     `json:"kind"`
	Category     string     `json:"category"`
	Title        string     `json:"title"`
	Icon         string     `json:"icon,omitempty"`
	Description  string     `json:"description,omitempty"`
	Tags         []string   `json:"tags,omitempty"`
	Inputs       []PortSpec `json:"inputs"`
	Outputs      []PortSpec `json:"outputs"`
	ConfigSchema string     `json:"configSchema,omitempty"`
	Credentials  []string   `json:"credentials,omitempty"`
}

// TriggerCatalogEntry describes one flow-start trigger for the Studio palette.
// Category is a key like a node's: "trigger" for the built-in start types,
// "erp" for an ERP event.
type TriggerCatalogEntry struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Category    string `json:"category"`
	ERPEvent    string `json:"erpEvent,omitempty"`
}

// CanvasCatalogResponse is the unified palette payload; the studio's node
// contract fixture is generated from it (nodes/nodereg/registry_test.go).
type CanvasCatalogResponse struct {
	Nodes    []NodeCatalogEntry    `json:"nodes"`
	Triggers []TriggerCatalogEntry `json:"triggers"`
	Logic    []LogicCatalogEntry   `json:"logic"`
}

var canvasBuiltinTriggers = []TriggerCatalogEntry{
	{Type: wftypes.TriggerManual, Title: "Manual", Description: "Run on demand from the editor or API.", Icon: "play", Category: nodes.CategoryTrigger},
	{Type: wftypes.TriggerScheduled, Title: "Schedule", Description: "Run on a cron schedule.", Icon: "clock", Category: nodes.CategoryTrigger},
	{Type: wftypes.TriggerHTTPHook, Title: "Webhook", Description: "Run when an external service POSTs to the public trigger URL.", Icon: "webhook", Category: nodes.CategoryTrigger},
}

// BuildCanvasCatalog assembles the unified palette payload from registries.
func BuildCanvasCatalog(nodeTypes []nodes.NodeType, logic []LogicCatalogEntry) CanvasCatalogResponse {
	return CanvasCatalogResponse{
		Nodes:    buildNodeCatalog(nodeTypes),
		Triggers: buildTriggerCatalog(),
		Logic:    logic,
	}
}

// Node kinds: the coarse role of a node on the canvas.
const (
	nodeKindTrigger       = "trigger"
	nodeKindDecisionTable = "decision_table"
	nodeKindLogic         = "logic"
	nodeKindAction        = "action"
)

// decisionTableNode is the logic node that evaluates a decision table.
const decisionTableNode = "decision-table"

// nodeKey is the id a graph node refers to its type by.
func nodeKey(nt nodes.NodeType) string {
	if nt.ID != "" {
		return nt.ID
	}
	return nt.Type
}

func buildNodeCatalog(nodeTypes []nodes.NodeType) []NodeCatalogEntry {
	out := make([]NodeCatalogEntry, 0, len(nodeTypes))
	for _, nt := range nodeTypes {
		var schemaStr string
		if nt.ConfigSchema != nil {
			b, err := json.Marshal(nt.ConfigSchema)
			if err == nil {
				schemaStr = string(b)
			}
		}
		out = append(out, NodeCatalogEntry{
			Key:          nodeKey(nt),
			Kind:         nodeKind(nodeKey(nt), nt.Category),
			Category:     nt.Category,
			Title:        nt.Name,
			Icon:         nt.Icon,
			Description:  nt.Description,
			Tags:         nt.Tags,
			Inputs:       toPortSpecs(nt.Inputs),
			Outputs:      toPortSpecs(nt.Outputs),
			ConfigSchema: schemaStr,
			Credentials:  nt.Credentials,
		})
	}
	return out
}

func toPortSpecs(params []nodes.Parameter) []PortSpec {
	out := make([]PortSpec, 0, len(params))
	for _, p := range params {
		out = append(out, PortSpec{
			Name:        p.Name,
			Type:        p.Type,
			Description: p.Description,
			Required:    p.Required,
			Repeated:    p.Repeated,
		})
	}
	return out
}

// nodeKind derives a node's kind from its category.
func nodeKind(key, category string) string {
	switch category {
	case nodes.CategoryTrigger:
		return nodeKindTrigger
	case nodes.CategoryLogic:
		if key == decisionTableNode {
			return nodeKindDecisionTable
		}
		return nodeKindLogic
	default:
		return nodeKindAction
	}
}

const erpTriggerType = "erp_event"

func formatERPEventTitle(eventName string) string {
	parts := strings.FieldsFunc(eventName, func(r rune) bool {
		return r == '.' || r == '_'
	})
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

func buildERPEventTriggers() []TriggerCatalogEntry {
	eventNames := make([]string, 0, len(erp.KnownEvents))
	for name := range erp.KnownEvents {
		eventNames = append(eventNames, name)
	}
	sort.Strings(eventNames)

	out := make([]TriggerCatalogEntry, 0, len(eventNames)+1)
	out = append(out, TriggerCatalogEntry{
		Type:        erpTriggerType,
		Title:       "Custom ERP Event",
		Description: "Start when any configured domain event fires (set event name on the trigger node).",
		Icon:        "zap",
		Category:    nodes.CategoryERP,
	})
	for _, eventName := range eventNames {
		out = append(out, TriggerCatalogEntry{
			Type:        erpTriggerType,
			Title:       formatERPEventTitle(eventName),
			Description: "Start when " + eventName + " is published on the domain event bus.",
			Icon:        "zap",
			Category:    nodes.CategoryERP,
			ERPEvent:    eventName,
		})
	}
	return out
}

func buildTriggerCatalog() []TriggerCatalogEntry {
	triggers := make([]TriggerCatalogEntry, len(canvasBuiltinTriggers))
	copy(triggers, canvasBuiltinTriggers)
	return append(triggers, buildERPEventTriggers()...)
}
