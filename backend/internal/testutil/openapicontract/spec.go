// Package openapicontract drives every documented OpenAPI operation
// (expanded across every entity/function) against either an in-process
// http.Handler or a live base URL, and classifies each response against the
// spec so a per-module coverage report can be produced. See
// backend/internal/platform/app/openapi_contract_test.go (in-process) and
// backend/internal/adapters/http/openapi_contract_live_test.go (live) for the
// two harnesses that share this engine.
package openapicontract

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Spec wraps a loaded OpenAPI document and exposes the lookups the engine
// needs (template operations, documented response codes, component schemas).
type Spec struct {
	Doc *openapi3.T
}

// LoadSpec loads and lightly validates the OpenAPI document at path (does not
// resolve external $refs beyond what the doc already inlines).
func LoadSpec(path string) (*Spec, error) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(path)
	if err != nil {
		return nil, fmt.Errorf("load openapi spec %s: %w", path, err)
	}
	return &Spec{Doc: doc}, nil
}

// TemplateOp is one (method, path-template) operation as declared in the
// spec, before entity/function expansion.
type TemplateOp struct {
	Method string
	Path   string
	Op     *openapi3.Operation
}

// TemplateOperations returns every GET/POST/PUT/PATCH/DELETE/HEAD operation
// in the spec in deterministic (path, method) order.
func (s *Spec) TemplateOperations() []TemplateOp {
	if s == nil || s.Doc == nil || s.Doc.Paths == nil {
		return nil
	}
	out := make([]TemplateOp, 0, 512)
	for path, item := range s.Doc.Paths.Map() {
		for method, op := range pathItemOperations(item) {
			out = append(out, TemplateOp{Method: method, Path: path, Op: op})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out
}

func pathItemOperations(item *openapi3.PathItem) map[string]*openapi3.Operation {
	ops := make(map[string]*openapi3.Operation, 6)
	if item.Get != nil {
		ops[http.MethodGet] = item.Get
	}
	if item.Post != nil {
		ops[http.MethodPost] = item.Post
	}
	if item.Put != nil {
		ops[http.MethodPut] = item.Put
	}
	if item.Patch != nil {
		ops[http.MethodPatch] = item.Patch
	}
	if item.Delete != nil {
		ops[http.MethodDelete] = item.Delete
	}
	if item.Head != nil {
		ops[http.MethodHead] = item.Head
	}
	return ops
}

// DocumentedStatuses returns the set of HTTP status codes the operation
// declares in its responses object (the "default" response is ignored since
// it has no fixed numeric code).
func DocumentedStatuses(op *openapi3.Operation) map[int]bool {
	out := map[int]bool{}
	if op == nil || op.Responses == nil {
		return out
	}
	for code := range op.Responses.Map() {
		n, err := strconv.Atoi(code)
		if err != nil {
			continue
		}
		out[n] = true
	}
	return out
}

// JSONRequestBodySchema returns the application/json request body schema
// declared directly on the operation, or nil when the operation has no body
// or the body schema is untyped ("type: object" with no properties, as used
// by the generic entity-create operation in the spec).
func JSONRequestBodySchema(op *openapi3.Operation) *openapi3.Schema {
	if op == nil || op.RequestBody == nil || op.RequestBody.Value == nil {
		return nil
	}
	mt := op.RequestBody.Value.Content.Get("application/json")
	if mt == nil || mt.Schema == nil {
		return nil
	}
	return mt.Schema.Value
}

// ComponentSchema looks up a named schema under components.schemas (e.g.
// "Entity_Account"). Returns nil when absent.
func (s *Spec) ComponentSchema(name string) *openapi3.Schema {
	if s == nil || s.Doc == nil || s.Doc.Components == nil {
		return nil
	}
	ref, ok := s.Doc.Components.Schemas[name]
	if !ok || ref == nil {
		return nil
	}
	return ref.Value
}

// RegisteredFunctions returns the function names declared in the spec's
// top-level "x-registered-functions" extension (mirrors
// docs/openapi-metadata.json's functions list; kept as a separate accessor
// so Expand can union both sources and never silently under-cover a
// function one list forgot).
func (s *Spec) RegisteredFunctions() []string {
	if s == nil || s.Doc == nil || s.Doc.Extensions == nil {
		return nil
	}
	raw, ok := s.Doc.Extensions["x-registered-functions"]
	if !ok {
		return nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if name, ok := item.(string); ok && name != "" {
			out = append(out, name)
		}
	}
	return out
}

// EntitySchemaKey maps a lowercase entity name (as listed in
// openapi-metadata.json) to its generated component schema key, e.g.
// "account" -> "Entity_Account". Mirrors the naming used by the OpenAPI
// generator (scripts/backend/gen_openapi.py).
func EntitySchemaKey(entityName string) string {
	if entityName == "" {
		return ""
	}
	return "Entity_" + strings.ToUpper(entityName[:1]) + entityName[1:]
}
