package workflow

import (
	"sync"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// Built-in workflow templates are defined in code (tenant-agnostic) and merged
// by the service with the platform, team and saved templates.
//
// The gallery offers a built-in only when the studio can work with the result:
// every node type is registered (the registry holds only what the studio
// offers), and the trigger is one the service stores.

// builtinTime is a fixed timestamp for built-in templates (they have no real
// creation time and must serialize deterministically).
var builtinTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// builtinNodeSpec describes a template node. Its ports are materialized from
// the node registry so they always match the catalog; Set overrides input
// values and Metadata is set verbatim on the node (run settings such as the
// error exit).
type builtinNodeSpec struct {
	ID, Name, Type string
	X, Y           float64
	Set            map[string]any
	Metadata       map[string]string
}

// builtinTemplateSpec is the concise definition of a built-in template.
type builtinTemplateSpec struct {
	ID, Name, Description, Icon, Trigger string
	Tags                                 []string
	Nodes                                []builtinNodeSpec
	Edges                                []wftypes.Edge
	Settings                             []wftypes.TemplateSetting
}

// fromNodeParam converts a registry wftypes.Parameter into the model's wftypes.Parameter type.
func fromNodeParam(p nodes.Parameter) wftypes.Parameter {
	return wftypes.Parameter{
		Name: p.Name, Type: p.Type, Value: p.Value,
		Description: p.Description, Required: p.Required,
		Hidden: p.Hidden, Repeated: p.Repeated,
	}
}

// materializeNode builds a graph wftypes.Node from a spec, pulling ports from the node
// registry (nodes.Default) and applying the spec's overrides.
func materializeNode(s builtinNodeSpec) wftypes.Node {
	n := wftypes.Node{ID: s.ID, Name: s.Name, Type: s.Type, Position: wftypes.Position{X: s.X, Y: s.Y}, Metadata: s.Metadata}
	if nt, ok := nodes.Default.Lookup(s.Type); ok {
		n.Icon = nt.Icon
		for _, p := range nt.Inputs {
			mp := fromNodeParam(p)
			if v, has := s.Set[mp.Name]; has {
				mp.Value = v
			}
			n.Inputs = append(n.Inputs, mp)
		}
		for _, p := range nt.Outputs {
			n.Outputs = append(n.Outputs, fromNodeParam(p))
		}
	}
	if n.Inputs == nil {
		n.Inputs = []wftypes.Parameter{}
	}
	if n.Outputs == nil {
		n.Outputs = []wftypes.Parameter{}
	}
	return n
}

var (
	builtinOnce    sync.Once
	builtinCache   []wftypes.WorkflowTemplate
	builtinSources map[string]*wftypes.WorkflowTemplate
)

// builtinTemplates materializes (once) and returns the built-in templates the
// gallery offers.
func builtinTemplates() []wftypes.WorkflowTemplate {
	builtinOnce.Do(func() {
		specs := builtinTemplateSpecs()
		builtinCache = make([]wftypes.WorkflowTemplate, 0, len(specs))
		builtinSources = make(map[string]*wftypes.WorkflowTemplate, len(specs))
		for _, s := range specs {
			if t := materializeTemplate(s); templateOfferable(t) {
				source := templateSource(s)
				builtinCache = append(builtinCache, t)
				builtinSources[s.ID] = &source
			}
		}
	})
	return builtinCache
}

// builtinSource is a built-in template as it is written, with [[key]] where
// its settings go, or nil.
func builtinSource(id string) *wftypes.WorkflowTemplate {
	builtinTemplates()
	return builtinSources[id]
}

// materializeTemplate builds the template a spec describes, with the default
// of every setting filled in. A default that is not valid leaves its [[key]]
// in place (TestBuiltinSettings_HoldValidDefaults).
func materializeTemplate(s builtinTemplateSpec) wftypes.WorkflowTemplate {
	source := templateSource(s)
	values, err := templateSettingValues(s.Settings, nil)
	if err != nil {
		return source
	}
	return *withTemplateSettings(&source, values, "")
}

// templateSource builds the template of a spec without filling in its settings.
func templateSource(s builtinTemplateSpec) wftypes.WorkflowTemplate {
	t := wftypes.WorkflowTemplate{
		ID: s.ID, Name: s.Name, Description: s.Description,
		Icon: s.Icon, Tags: s.Tags, Trigger: s.Trigger,
		Edges: s.Edges, CreatedAt: builtinTime, UpdatedAt: builtinTime,
		Builtin: true, Settings: s.Settings,
	}
	for _, ns := range s.Nodes {
		t.Nodes = append(t.Nodes, materializeNode(ns))
	}
	if t.Edges == nil {
		t.Edges = []wftypes.Edge{}
	}
	t.SettingTexts = settingTexts(t)
	return t
}

// templateOfferable reports whether the studio can open and edit a workflow
// made from t: a stored trigger type and only registered nodes.
func templateOfferable(t wftypes.WorkflowTemplate) bool {
	switch t.Trigger {
	case wftypes.TriggerManual, wftypes.TriggerScheduled, wftypes.TriggerHTTPHook:
	default:
		return false
	}
	for _, n := range t.Nodes {
		if _, ok := nodes.Default.Lookup(n.Type); !ok {
			return false
		}
	}
	return true
}

// builtinTemplateByID returns a built-in template by id, or nil.
func builtinTemplateByID(id string) *wftypes.WorkflowTemplate {
	for i := range builtinTemplates() {
		if builtinTemplates()[i].ID == id {
			t := builtinTemplates()[i]
			return &t
		}
	}
	return nil
}

// builtinTemplateSpecs lists every built-in definition: the ERP automations
// of templates_builtins_erp.go.
func builtinTemplateSpecs() []builtinTemplateSpec {
	return erpTemplateSpecs()
}
