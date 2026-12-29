package openapicontract

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
)

// Transport abstracts issuing one HTTP request, so the same Runner can drive
// either an in-process http.Handler (HandlerTransport) or a live base URL
// (HTTPTransport).
type Transport interface {
	// Execute issues method+path (path always starts with "/api/...") with
	// the given JSON body (nil for none), applying whatever default headers
	// (auth bearer token, tenant/company scoping) the transport was built
	// with, and returns the response status and raw body.
	Execute(method, path string, body []byte) (status int, respBody []byte, err error)
}

// AuthRefreshingTransport can replace the bearer token between requests.
type AuthRefreshingTransport interface {
	Transport
	SetAuthorization(token string)
}

// HandlerTransport drives an in-process http.Handler via httptest, used by
// the CI contract suite against a freshly migrated Postgres.
type HandlerTransport struct {
	Handler    http.Handler
	Headers    map[string]string
	RemoteAddr string
}

func (t *HandlerTransport) SetAuthorization(token string) {
	if t.Headers == nil {
		t.Headers = map[string]string{}
	}
	t.Headers["Authorization"] = "Bearer " + token
}

func (t *HandlerTransport) Execute(method, path string, body []byte) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, method, path, r)
	if t.RemoteAddr != "" {
		req.RemoteAddr = t.RemoteAddr
	}
	if err := prepareRequest(req, t.Headers, body != nil); err != nil {
		return 0, nil, err
	}
	rec := httptest.NewRecorder()
	if isEventStream(path) {
		t.Handler.ServeHTTP(streamRecorder{rec, cancel}, req)
		if rec.Code == http.StatusOK {
			return rec.Code, rec.Body.Bytes(), validateStream(rec.Header(), rec.Body.Bytes())
		}
		return rec.Code, rec.Body.Bytes(), nil
	}
	t.Handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), nil
}

// HTTPTransport drives a real base URL over the network, used by the live
// contract suite against local/development servers.
type HTTPTransport struct {
	Client  *http.Client
	BaseURL string
	Headers map[string]string
}

func (t *HTTPTransport) SetAuthorization(token string) {
	if t.Headers == nil {
		t.Headers = map[string]string{}
	}
	t.Headers["Authorization"] = "Bearer " + token
}

func (t *HTTPTransport) Execute(method, path string, body []byte) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, strings.TrimRight(t.BaseURL, "/")+path, r)
	if err != nil {
		return 0, nil, err
	}
	if err := prepareRequest(req, t.Headers, body != nil); err != nil {
		return 0, nil, err
	}
	resp, err := t.Client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	if isEventStream(path) && resp.StatusCode == http.StatusOK {
		frame, err := readStreamFrame(resp.Body)
		if err != nil {
			return resp.StatusCode, nil, err
		}
		return resp.StatusCode, frame, validateStream(resp.Header, frame)
	}
	raw, err := io.ReadAll(resp.Body)
	return resp.StatusCode, raw, err
}

// SkipFunc decides whether an operation should be skipped entirely (e.g. a
// write operation while the runner is in read-safe mode, or a hard denylist
// entry). Skipped operations are recorded in the report as SKIPPED, not PASS
// or HARD, so they don't count toward module coverage.
type SkipFunc func(op Operation, module string) (skip bool, reason string)

// Runner drives every expanded Operation through a Transport and classifies
// the outcome.
type Runner struct {
	Transport Transport
	Modules   *ModuleMap
	Spec      *Spec
	Registry  *Registry
	Skip      SkipFunc
	// PrepareEntityCreate adds scenario-specific fields to the synthesized
	// body of an entity collection POST. An error fails the operation.
	PrepareEntityCreate func(Operation, map[string]any) error
	// RefreshAuth mints a fresh bearer token before credential-invalidating
	// operations (e.g. tenant-wide JWT rotate) that are deferred to the end of
	// the sweep so they do not poison the remainder of the run.
	RefreshAuth func() string
}

// Run executes ops in lifecycle order (schema/list before create before
// get/update/delete, so registry-recorded IDs from a create are available to
// later operations on the same entity) and returns the aggregated report.
func (r *Runner) Run(ops []Operation) *Report {
	ordered := OrderForLifecycle(ops, r.Spec)
	regular, deferred := partitionCredentialInvalidating(ordered)
	report := NewReport()
	report.SetSpec(r.Spec)
	for _, op := range regular {
		r.runOne(report, op)
	}
	for _, op := range deferred {
		r.refreshAuthIfNeeded()
		r.runOne(report, op)
	}
	return report
}

func partitionCredentialInvalidating(ops []Operation) (regular, deferred []Operation) {
	for _, op := range ops {
		if InvalidatesBearerToken(op) {
			deferred = append(deferred, op)
		} else {
			regular = append(regular, op)
		}
	}
	return regular, deferred
}

func (r *Runner) refreshAuthIfNeeded() {
	if r.RefreshAuth == nil {
		return
	}
	refresher, ok := r.Transport.(AuthRefreshingTransport)
	if !ok {
		return
	}
	if token := strings.TrimSpace(r.RefreshAuth()); token != "" {
		refresher.SetAuthorization(token)
	}
}

func (r *Runner) runOne(report *Report, op Operation) {
	module := r.Modules.Owner(op)
	if r.Skip != nil {
		if skip, reason := r.Skip(op, module); skip {
			report.RecordSkipped(module, op, reason)
			return
		}
	}
	res := r.execute(op)
	report.Record(module, op, res)
	if op.Kind == KindEntity && op.Method == http.MethodGet && res.StatusCode == http.StatusOK &&
		(strings.EqualFold(op.EntityName, "user") || strings.EqualFold(op.EntityName, "employee")) {
		if id := extractReferenceID(res.Body); id != "" {
			r.Registry.RecordReferenceID(op.EntityName, id)
		}
	}
	if op.Kind == KindEntity && op.Method == http.MethodPost && res.StatusCode == http.StatusCreated {
		if id := extractCreatedID(res.Body); id != "" {
			r.Registry.RecordCreatedID(op.EntityName, id)
		}
	}
	if op.Method == http.MethodPost && op.PathTemplate == savedTemplatesPath && res.StatusCode == http.StatusOK {
		r.Registry.RecordCreatedID("saved-template", extractCreatedID(res.Body))
	}
	if op.Method == http.MethodPost && op.PathTemplate == workflowPath && res.StatusCode == http.StatusCreated {
		r.Registry.RecordCreatedID("workflow", extractCreatedID(res.Body))
	}
}

// Result is the raw outcome of executing one Operation.
type Result struct {
	StatusCode int
	Body       []byte
	Err        error
}

func (r *Runner) execute(op Operation) Result {
	entityCtx := op.EntityName
	if op.Kind == KindFunction {
		entityCtx = op.FunctionName
	}
	if op.PathTemplate == savedTemplatesPath+"/{id}" {
		entityCtx = "saved-template"
	}
	if workflowFixtureStage(op) > 0 {
		entityCtx = "workflow"
	}
	path := pathParamPattern.ReplaceAllStringFunc(op.PathTemplate, func(token string) string {
		name := strings.TrimSuffix(strings.TrimPrefix(token, "{"), "}")
		return r.Registry.ResolvePathParam(name, entityCtx)
	})
	if op.PathTemplate == workflowTenantPath+"/dependencies" {
		path += "?kind=entity&id=Task"
	} else {
		path += SynthesizeQuery(op.Spec, r.Registry)
	}

	body := ProbeRequestBody(op)
	if body == nil && (op.Method == http.MethodPost || op.Method == http.MethodPatch || op.Method == http.MethodPut) {
		payload := SynthesizeOperationBody(requestBodySchemaFor(op, r.Spec), r.Registry, op)
		if payload == nil {
			payload = map[string]any{}
		}
		if r.PrepareEntityCreate != nil && isEntityCollectionCreate(op) {
			if err := r.PrepareEntityCreate(op, payload); err != nil {
				return Result{Err: err}
			}
		}
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return Result{Err: err}
		}
	}

	status, respBody, err := r.Transport.Execute(op.Method, path, body)
	return Result{StatusCode: status, Body: respBody, Err: err}
}

func applyTransportHeaders(hdr http.Header, defaults map[string]string, path string, hasJSONBody bool) {
	for k, v := range defaults {
		hdr.Set(k, v)
	}
	for k, v := range ExtraRequestHeaders(Operation{PathTemplate: path}) {
		hdr.Set(k, v)
	}
	if hasJSONBody {
		hdr.Set("Content-Type", "application/json")
	}
}

// requestBodySchemaFor resolves the schema used to synthesize op's request
// body: entity creates use the per-entity component schema (the generic path
// operation body in the spec is a bare "object"); everything else uses the
// body declared directly on the operation (e.g. ListRequest).
func requestBodySchemaFor(op Operation, spec *Spec) *openapi3.Schema {
	if isEntityCollectionCreate(op) || (op.Kind == KindEntity && (op.Method == http.MethodPatch || op.Method == http.MethodPut)) {
		return spec.ComponentSchema(EntitySchemaKey(op.EntityName))
	}
	return JSONRequestBodySchema(op.Spec)
}

// OrderForLifecycle preserves create/read/update/action/delete semantics and
// honors generated foreign-key references across entity types.
func OrderForLifecycle(ops []Operation, spec *Spec) []Operation {
	out := make([]Operation, len(ops))
	copy(out, ops)
	dependencyRanks := entityDependencyRanks(ops, spec)
	sort.SliceStable(out, func(i, j int) bool {
		left, right := lifecycleOrder(out[i], dependencyRanks), lifecycleOrder(out[j], dependencyRanks)
		if left.kind != right.kind {
			return left.kind < right.kind
		}
		if left.stage != right.stage {
			return left.stage < right.stage
		}
		if left.dependency != right.dependency {
			return left.dependency < right.dependency
		}
		if left.key != right.key {
			return left.key < right.key
		}
		return out[i].ID() < out[j].ID()
	})
	return out
}

type lifecycleSortKey struct {
	kind       int
	stage      int
	dependency int
	key        string
}

func lifecycleOrder(op Operation, dependencyRanks map[string]int) lifecycleSortKey {
	if op.Kind == KindFunction {
		return lifecycleSortKey{kind: 1, key: op.FunctionName}
	}
	if op.Kind == KindOther {
		if stage := workflowFixtureStage(op); stage > 0 {
			return lifecycleSortKey{kind: 2, stage: stage, key: op.PathTemplate}
		}
		return lifecycleSortKey{kind: 2, key: op.PathTemplate}
	}
	key := normalizeEntityLookup(op.EntityName)
	stage := entityOperationStage(op)
	dependency := dependencyRanks[key]
	if stage == 5 {
		dependency = -dependency
	}
	return lifecycleSortKey{kind: 0, stage: stage, dependency: dependency, key: key}
}

func entityOperationStage(op Operation) int {
	p := op.PathTemplate
	collection := strings.HasSuffix(strings.TrimSuffix(p, "/"), "/entities/"+op.EntityName)
	switch {
	case strings.HasSuffix(p, "/schema"):
		return 0
	case collection && op.Method == http.MethodGet:
		return 0
	case strings.HasSuffix(p, "/list") || strings.HasSuffix(p, "/filter") || strings.HasSuffix(p, "/search"):
		return 0
	case collection && op.Method == http.MethodPost:
		return 1
	case op.Method == http.MethodGet:
		return 2
	case op.Method == http.MethodPatch || op.Method == http.MethodPut:
		return 3
	case op.Method == http.MethodDelete:
		return 5
	default:
		return 4
	}
}

func entityDependencyRanks(ops []Operation, spec *Spec) map[string]int {
	entities := make(map[string]string)
	for _, op := range ops {
		if op.Kind == KindEntity {
			entities[normalizeEntityLookup(op.EntityName)] = op.EntityName
		}
	}
	dependencies := make(map[string][]string, len(entities))
	for key, entity := range entities {
		schema := spec.ComponentSchema(EntitySchemaKey(entity))
		if schema == nil {
			continue
		}
		seen := map[string]bool{}
		for _, field := range schema.Required {
			property := schema.Properties[field]
			if property == nil || property.Value == nil {
				continue
			}
			ref, _ := property.Value.Extensions["x-ref-entity"].(string)
			ref = normalizeEntityLookup(ref)
			if ref == "" || ref == key || entities[ref] == "" || seen[ref] {
				continue
			}
			seen[ref] = true
			dependencies[key] = append(dependencies[key], ref)
		}
	}

	ranks := make(map[string]int, len(entities))
	state := make(map[string]uint8, len(entities))
	var visit func(string) int
	visit = func(entity string) int {
		if state[entity] == 2 {
			return ranks[entity]
		}
		if state[entity] == 1 {
			return 0
		}
		state[entity] = 1
		rank := 0
		for _, dependency := range dependencies[entity] {
			if candidate := visit(dependency) + 1; candidate > rank {
				rank = candidate
			}
		}
		state[entity] = 2
		ranks[entity] = rank
		return rank
	}
	for entity := range entities {
		visit(entity)
	}
	return ranks
}

// extractCreatedID pulls data.id out of the standard {"data": {"id": ...}}
// entity envelope; returns "" when absent or unparsable.
func extractCreatedID(body []byte) string {
	var envelope struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return ""
	}
	return envelope.Data.ID
}

// extractReferenceID accepts either a single entity envelope or a collection
// envelope and returns its first row ID. Collection GETs run before creates,
// allowing user/employee foreign keys to reuse the authenticated fixture while
// keeping that fixture out of later generic update/delete paths.
func extractReferenceID(body []byte) string {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &envelope) != nil || len(envelope.Data) == 0 {
		return ""
	}
	var one struct {
		ID string `json:"id"`
	}
	if envelope.Data[0] == '{' && json.Unmarshal(envelope.Data, &one) == nil {
		return one.ID
	}
	var many []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(envelope.Data, &many) != nil || len(many) == 0 {
		return ""
	}
	return many[0].ID
}
