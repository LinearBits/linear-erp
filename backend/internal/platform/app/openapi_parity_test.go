//go:build !erp_custom

package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

var openapiPathParamRE = regexp.MustCompile(`\{[^{}]+\}`)
var openapiScopePrefixRE = regexp.MustCompile(`/t/\{tenantID\}|/c/\{companyID\}`)
var openapiSyntheticPluginStatusRE = regexp.MustCompile(`^/api/v1/plugins/[^/]+/status$`)

func openapiPathShape(pattern string) string {
	clean := strings.TrimSuffix(strings.TrimSpace(pattern), "/")
	if clean == "" {
		clean = pattern
	}
	return openapiPathParamRE.ReplaceAllString(clean, "{}")
}

func isSyntheticOpenAPIPath(pattern string) bool {
	clean := strings.TrimSuffix(strings.TrimSpace(pattern), "/")
	base := openapiScopePrefixRE.ReplaceAllString(clean, "")
	return openapiSyntheticPluginStatusRE.MatchString(base) || strings.HasSuffix(base, "/.well-known/jwks.json")
}

func canonicalOpenAPIPath(pattern string, paths map[string]any) string {
	clean := strings.TrimSuffix(strings.TrimSpace(pattern), "/")
	if clean == "" {
		clean = pattern
	}
	shape := openapiPathShape(clean)
	for existing := range paths {
		if openapiPathShape(existing) == shape {
			return existing
		}
	}
	return clean
}

func loadOpenAPIArtifacts(t *testing.T) ([]routeEntry, map[string]any) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "docs")
	routesPath := filepath.Join(root, "routes.json")
	swaggerPath := filepath.Join(root, "swagger", "swagger.json")

	routesRaw, err := os.ReadFile(routesPath)
	if err != nil {
		t.Fatalf("read routes.json: %v", err)
	}
	var routes []routeEntry
	if err := json.Unmarshal(routesRaw, &routes); err != nil {
		t.Fatalf("decode routes.json: %v", err)
	}

	swaggerRaw, err := os.ReadFile(swaggerPath)
	if err != nil {
		t.Fatalf("read swagger.json: %v", err)
	}
	var spec map[string]any
	if err := json.Unmarshal(swaggerRaw, &spec); err != nil {
		t.Fatalf("decode swagger.json: %v", err)
	}
	paths, ok := spec["paths"].(map[string]any)
	if !ok {
		t.Fatal("swagger.json missing paths object")
	}
	return routes, paths
}

func loadOpenAPISchemas(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "swagger", "swagger.json"))
	if err != nil {
		t.Fatalf("read swagger.json: %v", err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("decode swagger.json: %v", err)
	}
	components, ok := document["components"].(map[string]any)
	if !ok {
		t.Fatal("swagger.json missing components object")
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok {
		t.Fatal("swagger.json missing component schemas")
	}
	return schemas
}

type routeEntry struct {
	Method  string `json:"method"`
	Pattern string `json:"pattern"`
}

func TestOpenAPIUserCreationUsesFunctionDispatch(t *testing.T) {
	_, paths := loadOpenAPIArtifacts(t)
	if _, exists := paths["/api/v1/auth/users"]; exists {
		t.Fatal("OpenAPI advertises an unmounted user creation endpoint")
	}
	dispatch := paths["/api/v1/functions/{functionName}"].(map[string]any)
	post := dispatch["post"].(map[string]any)
	description, _ := post["description"].(string)
	if !strings.Contains(description, "`createUserWithDetails`") {
		t.Error("OpenAPI function dispatch does not document createUserWithDetails")
	}
}

func TestOpenAPIRoutesMatchSwagger(t *testing.T) {
	routes, paths := loadOpenAPIArtifacts(t)
	if len(routes) == 0 {
		t.Fatal("expected routes in routes.json")
	}

	missing := 0
	for _, entry := range routes {
		method := strings.ToLower(strings.TrimSpace(entry.Method))
		pattern := strings.TrimSpace(entry.Pattern)
		if pattern == "" || method == "" || isSyntheticOpenAPIPath(pattern) {
			continue
		}
		canonical := canonicalOpenAPIPath(pattern, paths)
		pathItem, ok := paths[canonical].(map[string]any)
		if !ok {
			t.Errorf("swagger missing path %q (from %s %s)", canonical, entry.Method, pattern)
			missing++
			continue
		}
		if _, ok := pathItem[method]; !ok {
			t.Errorf("swagger missing operation %s %s (canonical path %q)", strings.ToUpper(method), pattern, canonical)
			missing++
		}
	}
	if missing > 0 {
		t.Fatalf("%d route(s) missing from swagger.json", missing)
	}
}

func TestOpenAPIRoutesMatchRouterWalk(t *testing.T) {
	r, err := BuildOpenAPIRouter()
	if err != nil {
		t.Fatalf("BuildOpenAPIRouter: %v", err)
	}

	walked := make(map[string]struct{})
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		walked[method+" "+route] = struct{}{}
		// We don't need to log everything, just debug if needed
		if strings.Contains(route, "integrations") {
			t.Logf("WALKED: %s %s", method, route)
		}
		return nil
	}); err != nil {
		t.Fatalf("chi.Walk: %v", err)
	}

	routes, paths := loadOpenAPIArtifacts(t)
	documentedWalked := make(map[string]struct{}, len(walked))
	for key := range walked {
		_, pattern, ok := strings.Cut(key, " ")
		if !ok {
			t.Fatalf("invalid walked key %q", key)
		}
		if !isSyntheticOpenAPIPath(pattern) {
			documentedWalked[key] = struct{}{}
		}
	}
	documentedRoutes := 0
	for _, entry := range routes {
		if !isSyntheticOpenAPIPath(entry.Pattern) {
			documentedRoutes++
		}
	}
	if len(documentedWalked) != documentedRoutes {
		t.Errorf("route count mismatch: router walk=%d routes.json=%d", len(documentedWalked), documentedRoutes)

		// Create normalized map for checking
		normalizedWalked := make(map[string]struct{})
		for key := range documentedWalked {
			method, pattern, _ := strings.Cut(key, " ")
			clean := strings.TrimSuffix(strings.TrimSpace(pattern), "/")
			if clean == "" {
				clean = pattern
			}
			normalizedWalked[method+" "+clean] = struct{}{}
		}

		for key, item := range paths {
			if isSyntheticOpenAPIPath(key) {
				continue
			}
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			for method := range obj {
				walkKey := strings.ToUpper(method) + " " + key
				if _, ok := normalizedWalked[walkKey]; !ok {
					t.Errorf("ROUTES.JSON HAS IT BUT WALK MISSED IT: %s", walkKey)
				}
			}
		}
	}
}

func TestOpenAPIEntityCollectionResponsesUseListSchema(t *testing.T) {
	_, paths := loadOpenAPIArtifacts(t)
	collectionPaths := []string{
		"/api/v1/entities/{entityName}",
	}

	for _, pattern := range collectionPaths {
		pathItem, ok := paths[pattern].(map[string]any)
		if !ok {
			t.Fatalf("swagger missing entity collection path %q", pattern)
		}
		operation, ok := pathItem["get"].(map[string]any)
		if !ok {
			t.Fatalf("swagger missing GET operation for %q", pattern)
		}
		responses, ok := operation["responses"].(map[string]any)
		if !ok {
			t.Fatalf("swagger GET %q missing responses", pattern)
		}
		response, ok := responses["200"].(map[string]any)
		if !ok {
			t.Fatalf("swagger GET %q missing 200 response", pattern)
		}
		content, ok := response["content"].(map[string]any)
		if !ok {
			t.Fatalf("swagger GET %q missing response content", pattern)
		}
		media, ok := content["application/json"].(map[string]any)
		if !ok {
			t.Fatalf("swagger GET %q missing application/json response", pattern)
		}
		schema, ok := media["schema"].(map[string]any)
		if !ok {
			t.Fatalf("swagger GET %q missing response schema", pattern)
		}
		if got := schema["$ref"]; got != "#/components/schemas/ListResponse" {
			t.Errorf("swagger GET %q response schema = %v, want ListResponse", pattern, got)
		}
	}
}

func TestOpenAPIGenericEntityOperationsHaveTypedSuccessesAndOpenWrites(t *testing.T) {
	_, paths := loadOpenAPIArtifacts(t)
	for pattern, rawPathItem := range paths {
		if !strings.Contains(pattern, "/entities/{entityName}") {
			continue
		}
		pathItem, ok := rawPathItem.(map[string]any)
		if !ok {
			t.Fatalf("path item %q = %T", pattern, rawPathItem)
		}
		for method, rawOperation := range pathItem {
			if strings.HasPrefix(method, "x-") {
				continue
			}
			operation, ok := rawOperation.(map[string]any)
			if !ok {
				continue
			}
			responses, _ := operation["responses"].(map[string]any)
			hasTypedSuccess := false
			for status, rawResponse := range responses {
				if len(status) != 3 || status[0] != '2' {
					continue
				}
				response, _ := rawResponse.(map[string]any)
				content, _ := response["content"].(map[string]any)
				media, _ := content["application/json"].(map[string]any)
				if _, ok := media["schema"].(map[string]any); ok {
					hasTypedSuccess = true
					break
				}
			}
			if !hasTypedSuccess {
				t.Errorf("%s %q has no JSON success schema", strings.ToUpper(method), pattern)
			}

			requestBody, _ := operation["requestBody"].(map[string]any)
			content, _ := requestBody["content"].(map[string]any)
			media, _ := content["application/json"].(map[string]any)
			schema, _ := media["schema"].(map[string]any)
			if schema["type"] == "object" {
				_, hasProperties := schema["properties"]
				if !hasProperties && schema["additionalProperties"] != true {
					t.Errorf("%s %q has a closed generic object request", strings.ToUpper(method), pattern)
				}
			}
		}
	}
}

func TestOpenAPIEntitySearchContract(t *testing.T) {
	_, paths := loadOpenAPIArtifacts(t)
	matched := 0
	for pattern, rawPathItem := range paths {
		if !strings.HasSuffix(pattern, "/entities/{entityName}/search") {
			continue
		}
		matched++
		pathItem, _ := rawPathItem.(map[string]any)
		operation, _ := pathItem["post"].(map[string]any)
		requestBody, _ := operation["requestBody"].(map[string]any)
		if requestBody["required"] != true {
			t.Errorf("POST %s request body must be required", pattern)
		}
		requestContent, _ := requestBody["content"].(map[string]any)
		requestMedia, _ := requestContent["application/json"].(map[string]any)
		requestSchema, _ := requestMedia["schema"].(map[string]any)
		responses, _ := operation["responses"].(map[string]any)
		response, _ := responses["200"].(map[string]any)
		responseContent, _ := response["content"].(map[string]any)
		responseMedia, _ := responseContent["application/json"].(map[string]any)
		responseSchema, _ := responseMedia["schema"].(map[string]any)
		if requestSchema["$ref"] != "#/components/schemas/SearchRequest" {
			t.Errorf("POST %s request schema = %v", pattern, requestSchema["$ref"])
		}
		if responseSchema["$ref"] != "#/components/schemas/ListResponse" {
			t.Errorf("POST %s response schema = %v", pattern, responseSchema["$ref"])
		}
		badRequest, _ := responses["400"].(map[string]any)
		badRequestContent, _ := badRequest["content"].(map[string]any)
		problemMedia, _ := badRequestContent["application/problem+json"].(map[string]any)
		problemSchema, _ := problemMedia["schema"].(map[string]any)
		if problemSchema["$ref"] != "#/components/schemas/ErrorEnvelope" {
			t.Errorf("POST %s must document 400 application/problem+json", pattern)
		}
	}
	if matched != 1 {
		t.Fatalf("matched %d entity search paths, want 1", matched)
	}
}

func TestOpenAPISharedResponseSchemasMatchRuntime(t *testing.T) {
	schemas := loadOpenAPISchemas(t)

	errorEnvelope, _ := schemas["ErrorEnvelope"].(map[string]any)
	errorEnvelopeProps, _ := errorEnvelope["properties"].(map[string]any)
	errorDetails, _ := errorEnvelopeProps["error"].(map[string]any)
	errorProps, _ := errorDetails["properties"].(map[string]any)
	required, _ := errorDetails["required"].([]any)
	requiredSet := make(map[string]bool, len(required))
	for _, field := range required {
		if name, ok := field.(string); ok {
			requiredSet[name] = true
		}
	}
	for _, field := range []string{"type", "title", "status", "detail", "code", "message", "error_code"} {
		if !requiredSet[field] || errorProps[field] == nil {
			t.Errorf("ErrorEnvelope.error must require documented field %q", field)
		}
	}
	for _, field := range []string{"request_id", "trace_id", "details"} {
		if errorProps[field] == nil {
			t.Errorf("ErrorEnvelope.error missing runtime field %q", field)
		}
	}

	listResponse, _ := schemas["ListResponse"].(map[string]any)
	listProps, _ := listResponse["properties"].(map[string]any)
	data, _ := listProps["data"].(map[string]any)
	variants, _ := data["oneOf"].([]any)
	acceptsArray := false
	acceptsOpenObject := false
	for _, rawVariant := range variants {
		variant, _ := rawVariant.(map[string]any)
		switch variant["type"] {
		case "array":
			acceptsArray = true
		case "object":
			acceptsOpenObject = variant["additionalProperties"] == true
		}
	}
	meta, _ := listProps["meta"].(map[string]any)
	if !acceptsArray || !acceptsOpenObject || meta["additionalProperties"] != true {
		t.Fatalf("ListResponse must accept row arrays, paginated objects, and runtime meta")
	}
	dataObject, _ := variants[1].(map[string]any)
	dataObjectProps, _ := dataObject["properties"].(map[string]any)
	dataTotal, _ := dataObjectProps["total"].(map[string]any)
	metaProps, _ := meta["properties"].(map[string]any)
	metaTotal, _ := metaProps["total"].(map[string]any)
	if dataTotal["nullable"] != true || metaTotal["nullable"] != true {
		t.Fatal("ListResponse totals must accept null while count_mode is pending")
	}
	if totalExact, _ := dataObjectProps["total_exact"].(map[string]any); totalExact["type"] != "boolean" {
		t.Fatal("ListResponse paginated data must document total_exact")
	}

	searchRequest, _ := schemas["SearchRequest"].(map[string]any)
	searchProps, _ := searchRequest["properties"].(map[string]any)
	for _, field := range []string{"q", "search_fields", "limit", "size", "page", "count_mode", "include_items"} {
		if searchProps[field] == nil {
			t.Errorf("SearchRequest missing runtime field %q", field)
		}
	}

	probeResponse, _ := schemas["ProbeResponse"].(map[string]any)
	probeProps, _ := probeResponse["properties"].(map[string]any)
	checks, _ := probeProps["checks"].(map[string]any)
	checkValues, _ := checks["additionalProperties"].(map[string]any)
	probeRequired, _ := probeResponse["required"].([]any)
	requiredProbeFields := make(map[string]bool, len(probeRequired))
	for _, field := range probeRequired {
		if name, ok := field.(string); ok {
			requiredProbeFields[name] = true
		}
	}
	if !requiredProbeFields["status"] || !requiredProbeFields["checks"] || checkValues["type"] != "string" {
		t.Fatal("ProbeResponse must document the status and string-valued checks emitted by probe handlers")
	}
}

func TestOpenAPIErrorResponsesHaveSchemas(t *testing.T) {
	_, paths := loadOpenAPIArtifacts(t)
	probePaths := map[string]bool{
		"/healthz":    true,
		"/health":     true,
		"/api/health": true,
		"/readyz":     true,
		"/startupz":   true,
	}
	for pattern, rawPathItem := range paths {
		pathItem, _ := rawPathItem.(map[string]any)
		for method, rawOperation := range pathItem {
			if strings.HasPrefix(method, "x-") {
				continue
			}
			operation, ok := rawOperation.(map[string]any)
			if !ok {
				continue
			}
			responses, _ := operation["responses"].(map[string]any)
			for status, rawResponse := range responses {
				if len(status) != 3 || (status[0] != '4' && status[0] != '5') {
					continue
				}
				response, _ := rawResponse.(map[string]any)
				content, _ := response["content"].(map[string]any)
				if method == "get" && status == "404" && (pattern == "/docs" || pattern == "/openapi.json") {
					// When docs are disabled, the router handles these requests before the API middleware.
					plain, _ := content["text/plain"].(map[string]any)
					schema, _ := plain["schema"].(map[string]any)
					if schema["type"] != "string" {
						t.Errorf("GET %s 404 must describe the plain-text response when documentation is disabled", pattern)
					}
					continue
				}
				if method == "get" && pattern == "/api/v1/public/campaign-mail/l/{link}/{token}" && (status == "404" || status == "503") {
					// The reader of a mail follows this address in a browser, so what is wrong is said in a line of text.
					plain, _ := content["text/plain"].(map[string]any)
					schema, _ := plain["schema"].(map[string]any)
					if schema["type"] != "string" {
						t.Errorf("GET %s %s must describe the plain-text response a reader gets", pattern, status)
					}
					continue
				}
				mediaType := "application/problem+json"
				wantRef := "#/components/schemas/ErrorEnvelope"
				if probePaths[pattern] {
					mediaType = "application/json"
					wantRef = "#/components/schemas/ProbeResponse"
				}
				media, _ := content[mediaType].(map[string]any)
				schema, _ := media["schema"].(map[string]any)
				if schema["$ref"] != wantRef {
					t.Errorf("%s %s %s schema = %v, want %s %s", strings.ToUpper(method), pattern, status, schema["$ref"], mediaType, wantRef)
				}
			}
		}
	}
}

func TestOpenAPIReturnItemsAcceptArbitraryJSON(t *testing.T) {
	schemas := loadOpenAPISchemas(t)
	returns, _ := schemas["Entity_Return"].(map[string]any)
	properties, _ := returns["properties"].(map[string]any)
	items, ok := properties["items"].(map[string]any)
	if !ok || len(items) != 0 {
		t.Fatalf("Entity_Return.items schema = %#v, want unconstrained JSON value", properties["items"])
	}
}

func TestOpenAPIEnvelopeAcceptsObjectAndCollectionData(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "swagger", "swagger.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	components, _ := document["components"].(map[string]any)
	schemas, _ := components["schemas"].(map[string]any)
	envelope, _ := schemas["Envelope"].(map[string]any)
	properties, _ := envelope["properties"].(map[string]any)
	data, _ := properties["data"].(map[string]any)
	variants, _ := data["oneOf"].([]any)
	types := map[string]bool{}
	acceptsNull, _ := data["nullable"].(bool)
	for _, variant := range variants {
		if schema, ok := variant.(map[string]any); ok {
			if typ, ok := schema["type"].(string); ok {
				types[typ] = true
			}
			if nullable, _ := schema["nullable"].(bool); nullable {
				acceptsNull = true
			}
		}
	}
	if !acceptsNull {
		t.Fatal("Envelope.data must accept null command results")
	}
	if !types["object"] || !types["array"] {
		t.Fatalf("Envelope.data oneOf types = %v, want object and array", types)
	}
}

func TestOpenAPIEntityLifecycleDocumentsExpectedErrors(t *testing.T) {
	_, paths := loadOpenAPIArtifacts(t)
	cases := []struct {
		path     string
		method   string
		statuses []string
	}{
		{"/api/v1/entities/{entityName}", "post", []string{"201", "400", "405", "409", "422"}},
		{"/api/v1/entities/{entityName}/{id}", "get", []string{"200", "404"}},
		{"/api/v1/entities/{entityName}/{id}", "patch", []string{"200", "404", "405", "409", "422"}},
		{"/api/v1/entities/{entityName}/{id}", "delete", []string{"200", "404", "405", "409", "422"}},
		{"/api/v1/entities/{entityName}/{id}/rollback/{revisionId}", "post", []string{"200", "404", "405", "409", "422"}},
		{"/api/v1/entities/{entityName}/{id}/archive", "post", []string{"200", "404", "405", "409", "422"}},
	}

	for _, tc := range cases {
		pathItem, ok := paths[tc.path].(map[string]any)
		if !ok {
			t.Fatalf("swagger missing path %q", tc.path)
		}
		operation, ok := pathItem[tc.method].(map[string]any)
		if !ok {
			t.Fatalf("swagger missing %s %q", tc.method, tc.path)
		}
		responses, ok := operation["responses"].(map[string]any)
		if !ok {
			t.Fatalf("swagger %s %q missing responses", tc.method, tc.path)
		}
		for _, status := range tc.statuses {
			rawResponse, ok := responses[status]
			if !ok {
				t.Errorf("swagger %s %q missing %s response", tc.method, tc.path, status)
				continue
			}
			if status[0] == '2' {
				continue
			}
			response, _ := rawResponse.(map[string]any)
			content, _ := response["content"].(map[string]any)
			media, _ := content["application/problem+json"].(map[string]any)
			schema, _ := media["schema"].(map[string]any)
			if schema["$ref"] != "#/components/schemas/ErrorEnvelope" {
				t.Errorf("swagger %s %q %s must use application/problem+json ErrorEnvelope", tc.method, tc.path, status)
			}
		}
	}
}

func TestOpenAPIReadOnlyEntitiesMatchRuntimeMetadata(t *testing.T) {
	meta, err := BuildOpenAPIMetadata()
	if err != nil {
		t.Fatalf("BuildOpenAPIMetadata: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "swagger", "swagger.json"))
	if err != nil {
		t.Fatalf("read swagger.json: %v", err)
	}
	var documented struct {
		ReadOnlyEntities []string `json:"x-read-only-entities"`
	}
	if err := json.Unmarshal(raw, &documented); err != nil {
		t.Fatalf("decode swagger.json: %v", err)
	}
	want := make(map[string]bool, len(meta.ReadOnlyEntities))
	for _, name := range meta.ReadOnlyEntities {
		want[name] = true
	}
	got := make(map[string]bool, len(documented.ReadOnlyEntities))
	for _, name := range documented.ReadOnlyEntities {
		got[name] = true
	}
	if len(got) != len(want) {
		t.Fatalf("read-only entity count = %d, want %d: got=%v want=%v", len(got), len(want), documented.ReadOnlyEntities, meta.ReadOnlyEntities)
	}
	for name := range want {
		if !got[name] {
			t.Errorf("swagger missing read-only entity %q", name)
		}
	}
}
