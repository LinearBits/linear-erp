package openapicontract

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Kind classifies how a concrete Operation's owning module and request body
// were resolved.
type Kind string

const (
	KindEntity   Kind = "entity"
	KindFunction Kind = "function"
	KindOther    Kind = "other"
)

const (
	entityPathToken = "{entityName}"
	// functionPathToken is the documented function template token
	// ("/api/v1/functions/{functionName}"); functionPathTokenShort is the
	// router's ("/api/v1/functions/{fn}"). Both expand against the same
	// function list.
	functionPathToken      = "{functionName}"
	functionPathTokenShort = "{fn}"
)

// Metadata is the subset of backend/docs/openapi-metadata.json the engine
// needs to expand the generic /entities/{entityName}/* and
// /functions/{functionName} templates into one concrete operation per
// entity/function.
type Metadata struct {
	Entities         []string `json:"entities"`
	ReadOnlyEntities []string `json:"read_only_entities"`
	Functions        []string `json:"functions"`
}

// LoadMetadata reads openapi-metadata.json from path.
func LoadMetadata(path string) (*Metadata, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read openapi metadata %s: %w", path, err)
	}
	var meta Metadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, fmt.Errorf("parse openapi metadata %s: %w", path, err)
	}
	return &meta, nil
}

// Operation is one concrete, invokable request derived from the spec: a
// templated entity/function path expanded for a specific entity/function
// name, or a non-templated path used as-is. Path may still contain other
// {param} placeholders (e.g. {id}, {customerId}) that the runner resolves
// per-request from the fixture registry.
type Operation struct {
	Method             string
	PathTemplate       string
	Kind               Kind
	EntityName         string
	ReadOnlyEntity     bool
	FunctionName       string
	Spec               *openapi3.Operation
	DocumentedStatuses map[int]bool
}

// ID is a stable, human-readable identifier for reports and logs.
func (o Operation) ID() string {
	return o.Method + " " + o.PathTemplate
}

// Expand turns every template operation in spec into one or more concrete
// Operations, substituting {entityName} for every entry in meta.Entities and
// {functionName}/{fn} for every function name in the union of
// meta.Functions and the spec's own "x-registered-functions" extension (the
// two sources are generated independently and must not silently diverge —
// see openapi_metadata_test.go for the count-equality guard). Non-templated
// operations pass through unchanged.
func Expand(spec *Spec, meta *Metadata) []Operation {
	functions := unionFunctionNames(meta, spec)
	readOnlyEntities := make(map[string]bool, len(meta.ReadOnlyEntities))
	for _, entity := range meta.ReadOnlyEntities {
		readOnlyEntities[strings.ToLower(strings.TrimSpace(entity))] = true
	}
	var out []Operation
	for _, top := range spec.TemplateOperations() {
		switch {
		case strings.Contains(top.Path, entityPathToken):
			for _, entity := range meta.Entities {
				out = append(out, Operation{
					Method:             top.Method,
					PathTemplate:       strings.ReplaceAll(top.Path, entityPathToken, entity),
					Kind:               KindEntity,
					EntityName:         entity,
					ReadOnlyEntity:     readOnlyEntities[strings.ToLower(strings.TrimSpace(entity))],
					Spec:               top.Op,
					DocumentedStatuses: entityStatuses(top.Op, entity),
				})
			}
		case strings.Contains(top.Path, functionPathToken) || strings.Contains(top.Path, functionPathTokenShort):
			token := functionPathToken
			if strings.Contains(top.Path, functionPathTokenShort) {
				token = functionPathTokenShort
			}
			for _, fn := range functions {
				out = append(out, Operation{
					Method:             top.Method,
					PathTemplate:       strings.ReplaceAll(top.Path, token, fn),
					Kind:               KindFunction,
					FunctionName:       fn,
					Spec:               top.Op,
					DocumentedStatuses: DocumentedStatuses(top.Op),
				})
			}
		default:
			out = append(out, Operation{
				Method:             top.Method,
				PathTemplate:       top.Path,
				Kind:               KindOther,
				Spec:               top.Op,
				DocumentedStatuses: DocumentedStatuses(top.Op),
			})
		}
	}
	return out
}

func entityStatuses(op *openapi3.Operation, entity string) map[int]bool {
	statuses := DocumentedStatuses(op)
	for code := range statuses {
		ref := op.Responses.Status(code)
		if ref == nil || ref.Value == nil {
			continue
		}
		raw, scoped := ref.Value.Extensions["x-entity-names"]
		if !scoped {
			continue
		}
		delete(statuses, code)
		names, _ := raw.([]any)
		for _, name := range names {
			if value, ok := name.(string); ok && strings.EqualFold(value, entity) {
				statuses[code] = true
				break
			}
		}
	}
	return statuses
}

// unionFunctionNames merges meta.Functions with the spec's
// "x-registered-functions" extension, deduplicated and in stable order, so
// a name present in only one of the two generated sources still gets
// exercised instead of silently dropped.
func unionFunctionNames(meta *Metadata, spec *Spec) []string {
	seen := make(map[string]bool, len(meta.Functions))
	out := make([]string, 0, len(meta.Functions))
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	for _, fn := range meta.Functions {
		add(fn)
	}
	for _, fn := range spec.RegisteredFunctions() {
		add(fn)
	}
	return out
}
