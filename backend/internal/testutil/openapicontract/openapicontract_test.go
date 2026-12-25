package openapicontract

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// -- Expand -------------------------------------------------------------

func mustLoadSpecFromJSON(t *testing.T, raw string) *Spec {
	t.Helper()
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData([]byte(raw))
	if err != nil {
		t.Fatalf("load spec fixture: %v", err)
	}
	return &Spec{Doc: doc}
}

func TestExpandScopesDeleteValidationToDocumentedEntities(t *testing.T) {
	spec, err := LoadSpec("../../../docs/swagger/swagger.json")
	if err != nil {
		t.Fatal(err)
	}
	meta := &Metadata{Entities: []string{"purchaseorderitem", "stockadjustment", "customer"}}
	checked := 0
	for _, op := range Expand(spec, meta) {
		if op.Kind != KindEntity || op.Method != http.MethodDelete || op.PathTemplate != "/api/v1/entities/"+op.EntityName+"/{id}" {
			continue
		}
		checked++
		if !op.DocumentedStatuses[404] || op.DocumentedStatuses[422] != (op.EntityName != "customer") {
			t.Errorf("%s has unexpected statuses %v", op.ID(), op.DocumentedStatuses)
		}
	}
	if checked != len(meta.Entities) {
		t.Fatalf("checked %d entity deletes, want %d", checked, len(meta.Entities))
	}
}

const expandFixtureSpec = `{
  "openapi": "3.0.3",
  "info": {"title": "t", "version": "1"},
  "x-registered-functions": ["fnFromMeta", "fnOnlyInSpec"],
  "paths": {
    "/api/v1/entities/{entityName}": {
      "get": {"responses": {"200": {"description": "ok"}}}
    },
    "/api/v1/functions/{functionName}": {
      "post": {"responses": {"200": {"description": "ok"}}}
    },
    "/api/v1/t/{tenantID}/functions/{fn}": {
      "post": {"responses": {"200": {"description": "ok"}}}
    },
    "/api/v1/health": {
      "get": {"responses": {"200": {"description": "ok"}}}
    }
  }
}`

func TestExpand_EntityToken(t *testing.T) {
	spec := mustLoadSpecFromJSON(t, expandFixtureSpec)
	meta := &Metadata{Entities: []string{"account", "invoice"}, ReadOnlyEntities: []string{"invoice"}}
	ops := Expand(spec, meta)

	var entityOps int
	var readOnlyOps int
	for _, op := range ops {
		if op.Kind == KindEntity {
			entityOps++
			if op.PathTemplate != "/api/v1/entities/account" && op.PathTemplate != "/api/v1/entities/invoice" {
				t.Errorf("unexpected entity path template: %s", op.PathTemplate)
			}
			if op.ReadOnlyEntity {
				readOnlyOps++
				if op.EntityName != "invoice" {
					t.Errorf("unexpected read-only entity: %s", op.EntityName)
				}
			}
		}
	}
	if entityOps != 2 {
		t.Fatalf("expected 2 entity operations, got %d", entityOps)
	}
	if readOnlyOps != 1 {
		t.Fatalf("expected 1 read-only entity operation, got %d", readOnlyOps)
	}
}

func TestExpand_FunctionTokenAndScopedShortToken(t *testing.T) {
	spec := mustLoadSpecFromJSON(t, expandFixtureSpec)
	meta := &Metadata{Functions: []string{"fnFromMeta"}}
	ops := Expand(spec, meta)

	byPathPrefix := map[string]int{}
	for _, op := range ops {
		if op.Kind != KindFunction {
			continue
		}
		switch {
		case op.PathTemplate == "/api/v1/functions/fnFromMeta" || op.PathTemplate == "/api/v1/functions/fnOnlyInSpec":
			byPathPrefix["unscoped"]++
		case op.PathTemplate == "/api/v1/t/{tenantID}/functions/fnFromMeta" || op.PathTemplate == "/api/v1/t/{tenantID}/functions/fnOnlyInSpec":
			byPathPrefix["scoped"]++
		default:
			t.Errorf("unexpected function path template: %s", op.PathTemplate)
		}
	}
	// Union of meta.Functions ("fnFromMeta") and spec's x-registered-functions
	// ("fnFromMeta", "fnOnlyInSpec") must yield both names, for both the
	// unscoped {functionName} token and the scoped {fn} token.
	if byPathPrefix["unscoped"] != 2 {
		t.Errorf("expected 2 unscoped function ops (union of both sources), got %d", byPathPrefix["unscoped"])
	}
	if byPathPrefix["scoped"] != 2 {
		t.Errorf("expected 2 scoped {fn} function ops (union of both sources), got %d", byPathPrefix["scoped"])
	}
}

func TestExpand_NonTemplatedPassesThrough(t *testing.T) {
	spec := mustLoadSpecFromJSON(t, expandFixtureSpec)
	meta := &Metadata{}
	ops := Expand(spec, meta)

	var found bool
	for _, op := range ops {
		if op.Kind == KindOther && op.PathTemplate == "/api/v1/health" {
			found = true
		}
	}
	if !found {
		t.Error("expected non-templated /api/v1/health operation to pass through unchanged")
	}
}

// -- ModuleMap ------------------------------------------------------------

type fakeModuleOwner struct {
	routes    map[string]string
	entities  map[string]string
	functions map[string]string
}

func (f *fakeModuleOwner) EntityOwner(name string) (string, bool) {
	id, ok := f.entities[name]
	return id, ok
}

func (f *fakeModuleOwner) FunctionOwner(name string) (string, bool) {
	id, ok := f.functions[name]
	return id, ok
}

func (f *fakeModuleOwner) RouteOwner(path string) (string, bool) {
	id, ok := f.routes[path]
	return id, ok
}

func TestModuleMap_StripsPublicPrefix(t *testing.T) {
	owner := &fakeModuleOwner{routes: map[string]string{"/billing/webhooks/stripe": "billing"}}
	mm := NewModuleMap(owner)

	op := Operation{Kind: KindOther, Method: http.MethodPost, PathTemplate: "/api/v1/public/billing/webhooks/stripe"}
	if got := mm.Owner(op); got != "billing" {
		t.Errorf("Owner() = %q, want %q", got, "billing")
	}
}

func TestModuleMap_UnownedFallback(t *testing.T) {
	owner := &fakeModuleOwner{routes: map[string]string{}}
	mm := NewModuleMap(owner)

	op := Operation{Kind: KindOther, Method: http.MethodGet, PathTemplate: "/api/v1/nowhere"}
	if got := mm.Owner(op); got != unownedModule {
		t.Errorf("Owner() = %q, want %q", got, unownedModule)
	}
}

// -- Registry ---------------------------------------------------------------

func TestRegistry_ResolvesTenantAndCompanyIDCaseInsensitively(t *testing.T) {
	reg := NewRegistry(map[string]string{
		"tenantID":  "tenant-1",
		"companyID": "company-1",
	})

	cases := []struct {
		param string
		want  string
	}{
		{"tenantID", "tenant-1"},
		{"tenantId", "tenant-1"},
		{"companyID", "company-1"},
		{"companyId", "company-1"},
	}
	for _, c := range cases {
		if got := reg.ResolvePathParam(c.param, ""); got != c.want {
			t.Errorf("ResolvePathParam(%q) = %q, want %q", c.param, got, c.want)
		}
	}
}

func TestRegistry_FallsBackToPlaceholderWhenUnresolved(t *testing.T) {
	reg := NewRegistry(nil)
	if got := reg.ResolvePathParam("somethingUnseeded", ""); got != fallbackPlaceholderID {
		t.Errorf("ResolvePathParam() = %q, want fallback placeholder", got)
	}
}

func TestRegistry_UsesCreatedIDForEntityContext(t *testing.T) {
	reg := NewRegistry(nil)
	reg.RecordCreatedID("invoice", "row-123")
	if got := reg.ResolvePathParam("id", "invoice"); got != "row-123" {
		t.Errorf("ResolvePathParam(id) = %q, want %q", got, "row-123")
	}
}

func TestOrderForLifecycleHonorsEntityDependencies(t *testing.T) {
	stringType := openapi3.Types{"string"}
	spec := &Spec{Doc: &openapi3.T{Components: &openapi3.Components{Schemas: openapi3.Schemas{
		"Entity_Parent": &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"object"}}},
		"Entity_Child": &openapi3.SchemaRef{Value: &openapi3.Schema{
			Type:     &openapi3.Types{"object"},
			Required: []string{"parent_id"},
			Properties: openapi3.Schemas{
				"parent_id": &openapi3.SchemaRef{Value: &openapi3.Schema{
					Type:       &stringType,
					Extensions: map[string]any{"x-ref-entity": "parent"},
				}},
			},
		}},
	}}}}
	ops := []Operation{
		{Kind: KindEntity, EntityName: "child", Method: http.MethodPost, PathTemplate: "/api/v1/entities/child"},
		{Kind: KindEntity, EntityName: "parent", Method: http.MethodDelete, PathTemplate: "/api/v1/entities/parent/{id}"},
		{Kind: KindEntity, EntityName: "child", Method: http.MethodDelete, PathTemplate: "/api/v1/entities/child/{id}"},
		{Kind: KindEntity, EntityName: "parent", Method: http.MethodPost, PathTemplate: "/api/v1/entities/parent"},
		{Kind: KindEntity, EntityName: "parent", Method: http.MethodPost, PathTemplate: "/api/v1/entities/parent/{id}/archive"},
	}
	ordered := OrderForLifecycle(ops, spec)
	ids := make([]string, len(ordered))
	for i := range ordered {
		ids[i] = ordered[i].ID()
	}
	want := []string{
		"POST /api/v1/entities/parent",
		"POST /api/v1/entities/child",
		"POST /api/v1/entities/parent/{id}/archive",
		"DELETE /api/v1/entities/child/{id}",
		"DELETE /api/v1/entities/parent/{id}",
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("ordered operations = %v, want %v", ids, want)
	}
}

// -- Classify -----------------------------------------------------------

func TestClassify_MutationProbeValidationRejectionIsPass(t *testing.T) {
	op := Operation{
		Kind:               KindFunction,
		FunctionName:       "provisionNewTenant",
		DocumentedStatuses: map[int]bool{200: true},
	}
	outcome, detail := Classify(op, Result{StatusCode: http.StatusBadRequest, Body: []byte(`{"error":"x"}`)})
	if outcome != OutcomePass || detail != "mutation probe validation rejection" {
		t.Fatalf("Classify() = %s %q, want PASS mutation probe validation rejection", outcome, detail)
	}
}

func TestClassify_BillingWebhookSignatureProbeIsPass(t *testing.T) {
	op := Operation{PathTemplate: "/api/v1/public/billing/webhooks/stripe", DocumentedStatuses: map[int]bool{200: true}}
	outcome, _ := Classify(op, Result{StatusCode: http.StatusBadRequest, Body: []byte(`{"error":"x"}`)})
	if outcome != OutcomePass {
		t.Fatalf("Classify(400 billing webhook) = %s, want PASS", outcome)
	}
}

func TestClassify_OnlyADocumentedRedirectMayBeAPage(t *testing.T) {
	page := Result{StatusCode: http.StatusSeeOther, Body: []byte(`<a href="/erp">See Other</a>.`)}
	if outcome, detail := Classify(Operation{DocumentedStatuses: map[int]bool{http.StatusSeeOther: true}}, page); outcome != OutcomePass {
		t.Errorf("Classify(documented 303) = %s %q, want PASS", outcome, detail)
	}
	if outcome, _ := Classify(Operation{DocumentedStatuses: map[int]bool{http.StatusOK: true}}, page); outcome != OutcomeHard {
		t.Errorf("Classify(undocumented 303 page) = %s, want HARD", outcome)
	}
}

func TestClassify_500IsHard(t *testing.T) {
	op := Operation{DocumentedStatuses: map[int]bool{}}
	outcome, _ := Classify(op, Result{StatusCode: http.StatusInternalServerError})
	if outcome != OutcomeHard {
		t.Errorf("Classify(500) = %s, want HARD", outcome)
	}
}

func TestClassify_DocumentedOptionalUnavailableIsPass(t *testing.T) {
	op := Operation{DocumentedStatuses: map[int]bool{http.StatusServiceUnavailable: true}}
	outcome, detail := Classify(op, Result{StatusCode: http.StatusServiceUnavailable, Body: []byte(`{"error":"not configured"}`)})
	if outcome != OutcomePass || detail != "" {
		t.Fatalf("Classify(documented 503) = %s %q, want PASS", outcome, detail)
	}
}

func TestReportIncludesProblemDetailForSoftFailure(t *testing.T) {
	for _, body := range []string{
		`{"detail":"name is required"}`,
		`{"error":{"detail":"name is required"}}`,
	} {
		report := NewReport()
		report.Record("catalog", Operation{Method: http.MethodPost, PathTemplate: "/api/v1/entities/product"}, Result{
			StatusCode: http.StatusUnprocessableEntity,
			Body:       []byte(body),
		})
		detail := report.Modules["catalog"].Operations[0].Detail
		if !strings.Contains(detail, "name is required") {
			t.Fatalf("body %s detail = %q", body, detail)
		}
	}
}

func TestGateEntityPersistenceRoundTrip(t *testing.T) {
	report := NewReport()
	create := Operation{
		Method: http.MethodPost, PathTemplate: "/api/v1/entities/product",
		DocumentedStatuses: map[int]bool{201: true},
	}
	read := Operation{
		Method: http.MethodGet, PathTemplate: "/api/v1/entities/product/{id}",
		DocumentedStatuses: map[int]bool{200: true},
	}
	report.Record("catalog", create, Result{StatusCode: 201, Body: []byte(`{"data":{"id":"p1"}}`)})
	report.Record("catalog", read, Result{StatusCode: 200, Body: []byte(`{"data":{"id":"p1"}}`)})
	if err := report.GateEntityPersistenceRoundTrip(); err != nil {
		t.Fatal(err)
	}

	broken := NewReport()
	broken.Record("catalog", create, Result{StatusCode: 201, Body: []byte(`{"data":{"id":"p1"}}`)})
	broken.Record("catalog", read, Result{StatusCode: 404, Body: []byte(`{"detail":"missing"}`)})
	if err := broken.GateEntityPersistenceRoundTrip(); err == nil {
		t.Fatal("expected missing persistence round-trip error")
	}
}

func TestGateTenantEntityCreateCoverage(t *testing.T) {
	report := NewReport()
	report.Record("catalog", Operation{
		Kind: KindEntity, EntityName: "product", Method: http.MethodPost,
		PathTemplate: "/api/v1/entities/product", DocumentedStatuses: map[int]bool{201: true},
	}, Result{StatusCode: http.StatusCreated, Body: []byte(`{"data":{"id":"p1"}}`)})
	report.Record("audit", Operation{
		Kind: KindEntity, EntityName: "auditLog", ReadOnlyEntity: true, Method: http.MethodPost,
		PathTemplate: "/api/v1/entities/auditLog", DocumentedStatuses: map[int]bool{405: true},
	}, Result{StatusCode: http.StatusMethodNotAllowed, Body: []byte(`{"detail":"read-only"}`)})
	if err := report.GateTenantEntityCreateCoverage(); err != nil {
		t.Fatal(err)
	}

	broken := NewReport()
	broken.Record("catalog", Operation{
		Kind: KindEntity, EntityName: "product", Method: http.MethodPost,
		PathTemplate: "/api/v1/entities/product", DocumentedStatuses: map[int]bool{422: true},
	}, Result{StatusCode: http.StatusUnprocessableEntity, Body: []byte(`{"detail":"name is required"}`)})
	if err := broken.GateTenantEntityCreateCoverage(); err == nil {
		t.Fatal("expected entity create coverage error")
	}
}

func TestGateActionOwnedEntityCreate(t *testing.T) {
	op := Operation{
		Kind: KindEntity, EntityName: "stockcount", Method: http.MethodPost,
		PathTemplate: "/api/v1/entities/stockcount", DocumentedStatuses: map[int]bool{422: true},
	}
	for _, tc := range []struct {
		name   string
		result Result
		pass   bool
	}{
		{"domain guard", Result{StatusCode: http.StatusUnprocessableEntity, Body: []byte(`{"detail":"record a stock count with createStockCount"}`)}, true},
		{"generic validation", Result{StatusCode: http.StatusUnprocessableEntity, Body: []byte(`{"detail":"invalid input"}`)}, false},
		{"unexpected create", Result{StatusCode: http.StatusCreated, Body: []byte(`{"data":{"id":"count-1"}}`)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := NewReport()
			report.Record("inventory", op, tc.result)
			err := report.GateTenantEntityCreateCoverage()
			if (err == nil) != tc.pass {
				t.Fatalf("expected pass=%t, got %v", tc.pass, err)
			}
		})
	}
}

func TestGateTenantRejectsPlatformOnlyEntityCreate(t *testing.T) {
	op := Operation{
		Kind: KindEntity, EntityName: "workflowexecution", ReadOnlyEntity: true, Method: http.MethodPost,
		PathTemplate: "/api/v1/entities/workflowexecution", DocumentedStatuses: map[int]bool{403: true},
	}
	for _, status := range []int{http.StatusForbidden, http.StatusCreated, http.StatusMethodNotAllowed} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			report := NewReport()
			report.Record("workflow", op, Result{StatusCode: status})
			err := report.GateTenantEntityCreateCoverage()
			if (err == nil) != (status == http.StatusForbidden) {
				t.Fatalf("status %d: %v", status, err)
			}
		})
	}
}

func TestClassify_503WithJSONBodyIsSoft(t *testing.T) {
	op := Operation{DocumentedStatuses: map[int]bool{}}
	outcome, _ := Classify(op, Result{StatusCode: http.StatusServiceUnavailable, Body: []byte(`{"error":"not configured"}`)})
	if outcome != OutcomeSoft {
		t.Errorf("Classify(503, JSON) = %s, want SOFT", outcome)
	}
}

func TestClassify_501EmptyBodyIsSoft(t *testing.T) {
	op := Operation{DocumentedStatuses: map[int]bool{}}
	outcome, _ := Classify(op, Result{StatusCode: http.StatusNotImplemented})
	if outcome != OutcomeSoft {
		t.Errorf("Classify(501, empty) = %s, want SOFT", outcome)
	}
}

func TestClassify_TransportErrorIsHard(t *testing.T) {
	op := Operation{DocumentedStatuses: map[int]bool{}}
	outcome, _ := Classify(op, Result{Err: errTest})
	if outcome != OutcomeHard {
		t.Errorf("Classify(transport error) = %s, want HARD", outcome)
	}
}

var errTest = &testError{"boom"}

type testError struct{ msg string }

func (e *testError) Error() string { return e.msg }

// -- Skip / exercise helpers ---------------------------------------------

func TestSharedSkip_ExercisesInfraAndWebSocketPaths(t *testing.T) {
	skip := SharedSkip()
	cases := []string{
		"/metrics",
		"/api/v1/health",
		"/healthz",
		"/api/v1/pos/ws",
		"/api/v1/notifications/ws/subscribe",
	}
	for _, path := range cases {
		op := Operation{Kind: KindOther, Method: http.MethodGet, PathTemplate: path}
		if ok, _ := skip(op, "_unowned"); ok {
			t.Errorf("SharedSkip() unexpectedly skipped exercisable path %q", path)
		}
	}
}

func TestSharedSkip_ExercisesDenylistedFunctions(t *testing.T) {
	skip := SharedSkip()
	op := Operation{Kind: KindFunction, Method: http.MethodPost, FunctionName: "provisionNewTenant", PathTemplate: "/api/v1/functions/provisionNewTenant"}
	if ok, _ := skip(op, "tenants"); ok {
		t.Error("SharedSkip() unexpectedly skipped denylisted function (probed via empty body instead)")
	}
}

func TestSharedSkip_SkipsPlatformSuperuserMutations(t *testing.T) {
	skip := SharedSkip()
	op := Operation{Kind: KindOther, Method: http.MethodPost, PathTemplate: "/api/platform/tenants"}
	ok, reason := skip(op, "tenants")
	if !ok {
		t.Fatal("SharedSkip() did not skip platform superuser mutation")
	}
	if !strings.Contains(reason, "platform superuser") {
		t.Errorf("unexpected skip reason: %q", reason)
	}
}

func TestSharedSkip_AllowsOrdinaryRoutes(t *testing.T) {
	skip := SharedSkip()
	op := Operation{Kind: KindEntity, Method: http.MethodGet, EntityName: "account", PathTemplate: "/api/v1/entities/account"}
	if ok, _ := skip(op, "sales"); ok {
		t.Error("SharedSkip() unexpectedly skipped an ordinary entity route")
	}
}

func TestAllowsNonJSONResponse_InfraAndWebSocket(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/metrics", true},
		{"/api/v1/health", true},
		{"/api/v1/ws", true},
		{"/api/v1/workflow/tenants/{tenantId}/events/stream", true},
		{"/api/v1/public/campaign-mail/o/{token}", true},
		{"/api/v1/public/campaign-mail/l/{link}/{token}", true},
		{"/api/v1/entities/account", false},
	}
	for _, c := range cases {
		op := Operation{PathTemplate: c.path}
		if got := AllowsNonJSONResponse(op); got != c.want {
			t.Errorf("AllowsNonJSONResponse(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestRequiresEmptyMutationProbeBody_DenylistedFunctions(t *testing.T) {
	op := Operation{Kind: KindFunction, FunctionName: "provisionNewTenant"}
	if !RequiresEmptyMutationProbeBody(op) {
		t.Error("expected empty-body probe for denylisted function")
	}
	op = Operation{Kind: KindFunction, FunctionName: "listAccounts"}
	if RequiresEmptyMutationProbeBody(op) {
		t.Error("ordinary function should not require empty-body probe")
	}
}

func TestRecord_DoesNotDemoteDocumented4xxPassOnSchemaMismatch(t *testing.T) {
	report := NewReport()
	report.SetSpec(&Spec{}) // non-nil enables validation branch
	op := Operation{
		Method:             http.MethodGet,
		PathTemplate:       "/api/v1/entities/account",
		DocumentedStatuses: map[int]bool{401: true},
		Spec: &openapi3.Operation{
			Responses: openapi3.NewResponses(
				openapi3.WithStatus(401, &openapi3.ResponseRef{
					Value: &openapi3.Response{
						Content: openapi3.NewContentWithSchema(
							openapi3.NewStringSchema(),
							[]string{"application/json"},
						),
					},
				}),
			),
		},
	}
	// Platform error envelope uses an object at "error", not a string — would
	// fail VisitJSON if we validated 4xx bodies.
	body := []byte(`{"error":{"code":"unauthorized","detail":"invalid or expired token","status":401}}`)
	report.Record("sales", op, Result{StatusCode: http.StatusUnauthorized, Body: body})
	mr := report.Modules["sales"]
	if mr.Pass != 1 || mr.Soft != 0 {
		t.Fatalf("expected documented 401 to stay PASS, got pass=%d soft=%d detail=%q",
			mr.Pass, mr.Soft, mr.Operations[0].Detail)
	}
}

func TestProbeRequestBody_MutationAndWebhookProbes(t *testing.T) {
	mutation := Operation{Kind: KindFunction, Method: http.MethodPost, FunctionName: "provisionNewTenant"}
	if got := string(ProbeRequestBody(mutation)); got != "{}" {
		t.Fatalf("mutation probe body = %q, want {}", got)
	}
	webhook := Operation{Method: http.MethodPost, PathTemplate: "/api/v1/public/billing/webhooks/stripe"}
	if got := ProbeRequestBody(webhook); len(got) == 0 {
		t.Fatal("expected billing webhook probe body")
	}
	get := Operation{Method: http.MethodGet, PathTemplate: "/api/v1/entities/account"}
	if ProbeRequestBody(get) != nil {
		t.Fatal("GET should not have probe body")
	}
}

func TestProbeRequestBody_DeleteUserNeverTargetsCurrentActor(t *testing.T) {
	op := Operation{Kind: KindFunction, Method: http.MethodPost, FunctionName: "deleteUser"}
	if got := string(ProbeRequestBody(op)); got != `{"user_id":"`+fallbackPlaceholderID+`"}` {
		t.Fatalf("deleteUser probe body = %q", got)
	}
}

func TestRequestBodySchemaForUsesEntitySchemaOnScopedCreate(t *testing.T) {
	spec := mustLoadSpecFromJSON(t, `{
		"openapi":"3.0.3","info":{"title":"t","version":"1"},"paths":{},
		"components":{"schemas":{"Entity_Product":{"type":"object","required":["sku"],"properties":{"sku":{"type":"string"}}}}}
	}`)
	op := Operation{
		Kind: KindEntity, Method: http.MethodPost, EntityName: "product",
		PathTemplate: "/api/v1/t/{tenantID}/c/{companyID}/entities/product",
	}
	schema := requestBodySchemaFor(op, spec)
	if schema == nil || len(schema.Required) != 1 || schema.Required[0] != "sku" {
		t.Fatalf("scoped create schema = %#v", schema)
	}
}

func TestRequestBodySchemaForUsesEntitySchemaOnUpdate(t *testing.T) {
	spec := mustLoadSpecFromJSON(t, `{
		"openapi":"3.0.3","info":{"title":"t","version":"1"},"paths":{},
		"components":{"schemas":{"Entity_Product":{"type":"object","properties":{"description":{"type":"string"}}}}}
	}`)
	for _, method := range []string{http.MethodPatch, http.MethodPut} {
		op := Operation{
			Kind: KindEntity, Method: method, EntityName: "product",
			PathTemplate: "/api/v1/t/{tenantID}/entities/product/{id}",
		}
		if schema := requestBodySchemaFor(op, spec); schema == nil || schema.Properties["description"] == nil {
			t.Fatalf("%s update did not use product component schema", method)
		}
	}
}

func TestSynthesizeOperationBodyBuildsMutableUpdate(t *testing.T) {
	schema := &openapi3.Schema{
		Type: &openapi3.Types{"object"},
		Properties: openapi3.Schemas{
			"id":          &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
			"tenant_id":   &openapi3.SchemaRef{Value: openapi3.NewUUIDSchema()},
			"created_at":  &openapi3.SchemaRef{Value: openapi3.NewDateTimeSchema()},
			"description": &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
		},
	}
	for _, method := range []string{http.MethodPatch, http.MethodPut} {
		op := Operation{Kind: KindEntity, EntityName: "product", Method: method, PathTemplate: "/api/v1/entities/product/{id}"}
		body := SynthesizeOperationBody(schema, NewRegistry(nil), op)
		if len(body) != 1 || body["description"] == "" {
			t.Fatalf("%s body = %#v, want one non-empty mutable field", method, body)
		}
	}
}

func TestSynthesizeOperationBodyVariesStringsByScopeAndOperation(t *testing.T) {
	schema := &openapi3.Schema{
		Type:     &openapi3.Types{"object"},
		Required: []string{"name", "email"},
		Properties: openapi3.Schemas{
			"name":  &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
			"email": &openapi3.SchemaRef{Value: openapi3.NewStringSchema().WithFormat("email")},
		},
	}
	unscoped := Operation{Kind: KindEntity, EntityName: "customer", Method: http.MethodPost, PathTemplate: "/api/v1/entities/customer"}
	scoped := Operation{Kind: KindEntity, EntityName: "customer", Method: http.MethodPost, PathTemplate: "/api/v1/t/{tenantID}/entities/customer"}
	left := SynthesizeOperationBody(schema, NewRegistry(nil), unscoped)
	right := SynthesizeOperationBody(schema, NewRegistry(nil), scoped)
	if left["name"] == right["name"] || left["email"] == right["email"] {
		t.Fatalf("probe strings did not vary by scope: %#v vs %#v", left, right)
	}
}

func TestSynthesizeOperationBodyResolvesForeignKeyReference(t *testing.T) {
	refSchema := openapi3.NewStringSchema()
	refSchema.Extensions = map[string]any{"x-ref-entity": "employee"}
	schema := &openapi3.Schema{
		Type:       &openapi3.Types{"object"},
		Required:   []string{"employee_id"},
		Properties: openapi3.Schemas{"employee_id": &openapi3.SchemaRef{Value: refSchema}},
	}
	reg := NewRegistry(map[string]string{"employeeID": "employee-fixture"})
	op := Operation{Kind: KindEntity, EntityName: "shift", Method: http.MethodPost, PathTemplate: "/api/v1/entities/shift"}
	if got := SynthesizeOperationBody(schema, reg, op)["employee_id"]; got != "employee-fixture" {
		t.Fatalf("employee_id = %v", got)
	}
}

func TestSynthesizeOperationBodyUsesObjectForUnconstrainedJSON(t *testing.T) {
	schema := &openapi3.Schema{
		Type:     &openapi3.Types{"object"},
		Required: []string{"payload"},
		Properties: openapi3.Schemas{
			"payload": &openapi3.SchemaRef{Value: &openapi3.Schema{}},
		},
	}
	op := Operation{Kind: KindEntity, EntityName: "sample", Method: http.MethodPost, PathTemplate: "/api/v1/entities/sample"}
	body := SynthesizeOperationBody(schema, NewRegistry(nil), op)
	if payload, ok := body["payload"].(map[string]any); !ok || len(payload) != 0 {
		t.Fatalf("payload = %#v, want empty JSON object", body["payload"])
	}
}

func TestGenericTenantCreateProbeTargetsFixtureAndMustReject(t *testing.T) {
	schema := &openapi3.Schema{
		Type:     &openapi3.Types{"object"},
		Required: []string{"id", "name"},
		Properties: openapi3.Schemas{
			"id":   &openapi3.SchemaRef{Value: openapi3.NewUUIDSchema()},
			"name": &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
		},
	}
	reg := NewRegistry(map[string]string{"tenantID": "tenant-fixture"})
	op := Operation{
		Kind: KindEntity, EntityName: "tenant", Method: http.MethodPost,
		PathTemplate: "/api/v1/t/{tenantID}/entities/tenant",
	}
	if got := SynthesizeOperationBody(schema, reg, op)["id"]; got != "tenant-fixture" {
		t.Fatalf("tenant create id = %v", got)
	}
	if outcome, detail := Classify(op, Result{StatusCode: http.StatusConflict, Body: []byte(`{"detail":"exists"}`)}); outcome != OutcomePass || !strings.Contains(detail, "read-only") {
		t.Fatalf("tenant rejection classified as %s (%s)", outcome, detail)
	}
	if outcome, _ := Classify(op, Result{StatusCode: http.StatusCreated, Body: []byte(`{"data":{"id":"new"}}`)}); outcome != OutcomeHard {
		t.Fatalf("tenant create success classified as %s, want HARD", outcome)
	}
}

func TestExtractReferenceIDFromEntityEnvelopes(t *testing.T) {
	if got := extractReferenceID([]byte(`{"data":[{"id":"user-1"}]}`)); got != "user-1" {
		t.Fatalf("collection reference id = %q", got)
	}
	if got := extractReferenceID([]byte(`{"data":{"id":"employee-1"}}`)); got != "employee-1" {
		t.Fatalf("item reference id = %q", got)
	}
}

func TestInvalidatesBearerToken_AuthRevocationRoutes(t *testing.T) {
	for _, path := range []string{
		"/api/v1/auth/logout",
		"/api/v1/t/{tenantID}/auth/logout",
		"/api/v1/t/{tenantID}/c/{companyID}/auth/logout",
		"/api/v1/auth/admin/jwt/rotate",
	} {
		if !InvalidatesBearerToken(Operation{Method: http.MethodPost, PathTemplate: path}) {
			t.Errorf("expected %q to invalidate the bearer token", path)
		}
	}
	if InvalidatesBearerToken(Operation{Method: http.MethodGet, PathTemplate: "/api/v1/auth/logout"}) {
		t.Fatal("GET logout probe must not be treated as a credential mutation")
	}
}

func TestGateAuthenticatedEntityAccess(t *testing.T) {
	report := NewReport()
	report.Record("catalog", Operation{
		Method:             http.MethodGet,
		PathTemplate:       "/api/v1/entities/product",
		DocumentedStatuses: map[int]bool{http.StatusUnauthorized: true},
	}, Result{StatusCode: http.StatusUnauthorized, Body: []byte(`{"error":"unauthorized"}`)})
	report.Record("auth", Operation{
		Method:             http.MethodGet,
		PathTemplate:       "/api/v1/auth/me",
		DocumentedStatuses: map[int]bool{http.StatusUnauthorized: true},
	}, Result{StatusCode: http.StatusUnauthorized, Body: []byte(`{"error":"unauthorized"}`)})

	err := report.GateAuthenticatedEntityAccess()
	if err == nil || !strings.Contains(err.Error(), "catalog") {
		t.Fatalf("expected entity authorization failure, got %v", err)
	}
}

func TestGateAuthenticatedEntityAccess_AllowsForbiddenAppendOnlyEntity(t *testing.T) {
	report := NewReport()
	report.Record("audit", Operation{
		Method:             http.MethodDelete,
		PathTemplate:       "/api/v1/entities/auditlog/{id}",
		DocumentedStatuses: map[int]bool{http.StatusForbidden: true},
	}, Result{StatusCode: http.StatusForbidden, Body: []byte(`{"error":"append-only"}`)})

	if err := report.GateAuthenticatedEntityAccess(); err != nil {
		t.Fatalf("expected intentional 403 to pass authenticated-access gate, got %v", err)
	}
}

// -- Gate / manifest completeness ---------------------------------------

func TestGateContract_FailsOnSkippedOperations(t *testing.T) {
	report := NewReport()
	report.RecordSkipped("auth", Operation{Method: http.MethodPost, PathTemplate: "/api/platform/tenants"}, "platform superuser")
	if err := report.GateContract([]string{"auth"}, 0, nil); err == nil {
		t.Fatal("expected GateContract to fail on skipped operations")
	}
}

func TestGateWithRequiredModules_FailsOnMissingModule(t *testing.T) {
	report := NewReport()
	report.Record("sales", Operation{Method: http.MethodGet, PathTemplate: "/api/v1/entities/account", DocumentedStatuses: map[int]bool{200: true}}, Result{StatusCode: 200})

	required := RequiredModuleIDs([]ManifestInfo{
		{ID: "sales"},
		{ID: "inventory"}, // never appears in the report at all
	})
	err := report.GateWithRequiredModules(required)
	if err == nil {
		t.Fatal("expected GateWithRequiredModules to fail for a module with zero coverage")
	}
}

func TestGateWithRequiredModules_PassesWhenAllCovered(t *testing.T) {
	report := NewReport()
	report.Record("sales", Operation{Method: http.MethodGet, PathTemplate: "/api/v1/entities/account", DocumentedStatuses: map[int]bool{200: true}}, Result{StatusCode: 200})

	required := RequiredModuleIDs([]ManifestInfo{{ID: "sales"}})
	if err := report.GateWithRequiredModules(required); err != nil {
		t.Fatalf("expected GateWithRequiredModules to pass, got: %v", err)
	}
}

func TestGateWithRequiredModules_PassesWhenModuleIsIntentionallySkipped(t *testing.T) {
	report := NewReport()
	report.RecordSkipped("export", Operation{Method: http.MethodPost, PathTemplate: "/api/v1/export"}, "read-safe mode")
	if err := report.GateWithRequiredModules([]string{"export"}); err != nil {
		t.Fatalf("expected intentionally skipped module to satisfy coverage, got %v", err)
	}
}

func TestRequiredModuleIDs_ExcludesEmptyAndExplicitExcludes(t *testing.T) {
	got := RequiredModuleIDs([]ManifestInfo{
		{ID: "sales"},
		{ID: "empty_stub", Empty: true},
		{ID: "test"},
	}, "test")

	want := map[string]bool{"sales": true}
	if len(got) != len(want) {
		t.Fatalf("RequiredModuleIDs() = %v, want only %v", got, want)
	}
	for _, id := range got {
		if !want[id] {
			t.Errorf("RequiredModuleIDs() unexpectedly included %q", id)
		}
	}
}

// -- HEAD inclusion -----------------------------------------------------

func TestPathItemOperations_IncludesHEAD(t *testing.T) {
	spec := mustLoadSpecFromJSON(t, `{
  "openapi": "3.0.3",
  "info": {"title": "t", "version": "1"},
  "paths": {
    "/api/v1/health": {
      "get": {"responses": {"200": {"description": "ok"}}},
      "head": {"responses": {"200": {"description": "ok"}}}
    }
  }
}`)
	ops := spec.TemplateOperations()
	var sawHEAD bool
	for _, op := range ops {
		if op.Method == http.MethodHead && op.Path == "/api/v1/health" {
			sawHEAD = true
		}
	}
	if !sawHEAD {
		t.Fatal("expected HEAD /api/v1/health in TemplateOperations")
	}
}

// -- Soft ceiling gate --------------------------------------------------

func TestGateWithRequiredModulesAndSoftCeiling_SkipsWhenMaxSoftPctZero(t *testing.T) {
	report := NewReport()
	// 100% soft — would fail a positive ceiling, but maxSoftPct<=0 skips it.
	for i := 0; i < 12; i++ {
		report.Record("sales", Operation{
			Method: http.MethodGet, PathTemplate: "/api/v1/entities/account",
			DocumentedStatuses: map[int]bool{200: true},
		}, Result{StatusCode: 400, Body: []byte(`{"error":"x"}`)})
	}
	if err := report.GateWithRequiredModulesAndSoftCeilingFor([]string{"sales"}, 0, nil); err != nil {
		t.Fatalf("expected soft ceiling skipped when maxSoftPct<=0, got: %v", err)
	}
}

func TestGateWithRequiredModulesAndSoftCeiling_FailsWhenOverCeiling(t *testing.T) {
	report := NewReport()
	for i := 0; i < 12; i++ {
		report.Record("sales", Operation{
			Method: http.MethodGet, PathTemplate: "/api/v1/entities/account",
			DocumentedStatuses: map[int]bool{200: true},
		}, Result{StatusCode: 400, Body: []byte(`{"error":"x"}`)})
	}
	err := report.GateWithRequiredModulesAndSoftCeilingFor([]string{"sales"}, 50, nil)
	if err == nil {
		t.Fatal("expected soft ceiling failure")
	}
	if !strings.Contains(err.Error(), "sales") {
		t.Errorf("expected sales listed in soft ceiling error, got: %v", err)
	}
}

func TestGateWithRequiredModulesAndSoftCeilingFor_ScopesModules(t *testing.T) {
	report := NewReport()
	// pos_session is 100% soft — would fail a global 15% ceiling.
	for i := 0; i < 12; i++ {
		report.Record("pos_session", Operation{
			Method: http.MethodGet, PathTemplate: "/api/v1/entities/pos_session",
			DocumentedStatuses: map[int]bool{200: true},
		}, Result{StatusCode: 400, Body: []byte(`{"error":"x"}`)})
	}
	// sales is clean.
	for i := 0; i < 12; i++ {
		report.Record("sales", Operation{
			Method: http.MethodGet, PathTemplate: "/api/v1/entities/sale",
			DocumentedStatuses: map[int]bool{200: true},
		}, Result{StatusCode: 200, Body: []byte(`[]`)})
	}
	if err := report.GateWithRequiredModulesAndSoftCeilingFor(
		[]string{"sales", "pos_session"}, 15, []string{"sales"},
	); err != nil {
		t.Fatalf("expected scoped soft ceiling to ignore pos_session, got: %v", err)
	}
	if err := report.GateWithRequiredModulesAndSoftCeilingFor(
		[]string{"sales", "pos_session"}, 15, []string{"pos_session"},
	); err == nil {
		t.Fatal("expected scoped soft ceiling to fail on pos_session")
	}
}

func TestGateWithRequiredModulesAndSoftCeiling_PassesUnderCeiling(t *testing.T) {
	report := NewReport()
	for i := 0; i < 10; i++ {
		report.Record("sales", Operation{
			Method: http.MethodGet, PathTemplate: "/api/v1/entities/account",
			DocumentedStatuses: map[int]bool{200: true},
		}, Result{StatusCode: 200})
	}
	report.Record("sales", Operation{
		Method: http.MethodGet, PathTemplate: "/api/v1/entities/account",
		DocumentedStatuses: map[int]bool{200: true},
	}, Result{StatusCode: 400, Body: []byte(`{"error":"x"}`)})
	if err := report.GateWithRequiredModulesAndSoftCeilingFor([]string{"sales"}, 50, nil); err != nil {
		t.Fatalf("expected soft ceiling to pass, got: %v", err)
	}
}

// -- Query param synthesis ----------------------------------------------

func TestSynthesizeQuery_Defaults(t *testing.T) {
	reg := NewRegistry(map[string]string{"customerId": "cust-1"})
	op := &openapi3.Operation{
		Parameters: openapi3.Parameters{
			{Value: &openapi3.Parameter{
				Name: "q", In: openapi3.ParameterInQuery,
				Schema: &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}},
			}},
			{Value: &openapi3.Parameter{
				Name: "limit", In: openapi3.ParameterInQuery,
				Schema: &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"integer"}}},
			}},
			{Value: &openapi3.Parameter{
				Name: "active", In: openapi3.ParameterInQuery,
				Schema: &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"boolean"}}},
			}},
			{Value: &openapi3.Parameter{
				Name: "customerId", In: openapi3.ParameterInQuery,
				Schema: &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}, Format: "uuid"}},
			}},
			{Value: &openapi3.Parameter{
				Name: "id", In: openapi3.ParameterInPath,
				Schema: &openapi3.SchemaRef{Value: &openapi3.Schema{Type: &openapi3.Types{"string"}}},
			}},
		},
	}
	got := SynthesizeQuery(op, reg)
	if !strings.HasPrefix(got, "?") {
		t.Fatalf("expected query suffix starting with ?, got %q", got)
	}
	for _, want := range []string{"q=test", "limit=1", "active=true", "customerId=cust-1"} {
		if !strings.Contains(got, want) {
			t.Errorf("SynthesizeQuery() = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, "id=") {
		t.Errorf("SynthesizeQuery() unexpectedly included path param: %q", got)
	}
}

func TestManifestInfosFrom_MarksEmpty(t *testing.T) {
	infos := ManifestInfosFrom([]ManifestSurface{
		{ID: "sales", Routes: 1},
		{ID: "stub"},
	})
	if len(infos) != 2 {
		t.Fatalf("len = %d, want 2", len(infos))
	}
	if infos[0].Empty {
		t.Error("sales should not be Empty")
	}
	if !infos[1].Empty {
		t.Error("stub should be Empty")
	}
}
