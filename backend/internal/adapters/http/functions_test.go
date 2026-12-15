package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// functionHandlerWithScope injects tenant scope with the given role so RBAC checks pass in tests.
func functionHandlerWithScope(h http.Handler, role string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := tenant.WithScope(
			r.Context(),
			tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "test-user", Role: role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func functionHandlerWithAdminScope(h http.Handler) http.Handler {
	return functionHandlerWithScope(h, "admin")
}

func TestEntitySupportState_NewlyEnabledCSVEntities(t *testing.T) {
	cases := []string{
		"Task",
		"task_template",
		"PriceHistory",
		"POSTerminalConfig",
		"UnitOfMeasure",
	}

	for _, entity := range cases {
		if got := entitypolicy.EntitySupportStateInternal(entity); got != entitypolicy.SupportImplemented {
			t.Fatalf("expected %q to be implemented, got %s", entity, got)
		}
	}
}

func TestGenericFunctionFallback_UnregisteredReturns403(t *testing.T) {
	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{Repo: newMockRepo(), Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	handler := functionHandlerWithAdminScope(fh.Routes())
	resp := doPost(t, handler, "/nonExistentFunction12345", map[string]any{"foo": "bar"})
	// Strict mode is unconditional — unregistered functions are denied with 403.
	if resp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unregistered function, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestFunctionInvoke_UnregisteredReturns403(t *testing.T) {
	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{Repo: newMockRepo(), Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	handler := functionHandlerWithAdminScope(fh.Routes())
	resp := doPost(t, handler, "/nonExistentFunction12345", map[string]any{"foo": "bar"})
	// Strict mode is unconditional — unregistered functions are denied with 403.
	if resp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unregistered function, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestFunctionInvoke_EnforcesSensitiveFunctionPermission(t *testing.T) {
	repo := newMockRepo()
	registry := functions.NewRegistry()
	registry.RegisterFunc("adjustStock", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"success": true}, nil
	}, functions.WithPermission("stocklevel", "edit"))
	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{
		Repo:     repo,
		Registry: registry,
		Authz:    testAuthz,
	})
	if err != nil {
		t.Fatalf("new function handler with deps: %v", err)
	}

	viewerHandler := functionHandlerWithScope(fh.Routes(), "viewer")
	viewerResp := doPost(t, viewerHandler, "/adjustStock", map[string]any{"quantity": 1})
	if viewerResp.Code != http.StatusForbidden {
		t.Fatalf(
			"expected 403 for viewer invoking adjustStock, got %d body=%s",
			viewerResp.Code,
			viewerResp.Body.String(),
		)
	}

	adminHandler := functionHandlerWithScope(fh.Routes(), "admin")
	adminResp := doPost(t, adminHandler, "/adjustStock", map[string]any{"quantity": 1})
	if adminResp.Code != http.StatusOK {
		t.Fatalf(
			"expected 200 for admin invoking adjustStock, got %d body=%s",
			adminResp.Code,
			adminResp.Body.String(),
		)
	}
	for _, padded := range []string{"/adjustStock%20", "/%20adjustStock"} {
		paddedResp := doPost(t, adminHandler, padded, map[string]any{"quantity": 1})
		if paddedResp.Code != http.StatusBadRequest {
			t.Fatalf(
				"expected 400 for whitespace-padded function path %q, got %d body=%s",
				padded,
				paddedResp.Code,
				paddedResp.Body.String(),
			)
		}
	}
}

func TestFunctionInvoke_TagsOwnedFunctionWithModuleContext(t *testing.T) {
	repo := newMockRepo()
	registry := functions.NewRegistry()
	registry.RegisterFunc("ownedFunction", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if got := logging.ModuleFromContext(ctx); got != "sales" {
			t.Fatalf("module context = %q, want sales", got)
		}
		return map[string]any{"success": true}, nil
	}, functions.WithAllowAll())
	host, err := pluginkit.NewHost([]pluginkit.Manifest{{
		ID:        "sales",
		Version:   "1.0.0",
		Title:     "Sales",
		Functions: []string{"ownedFunction"},
		Core:      true,
	}})
	if err != nil {
		t.Fatalf("new plugin host: %v", err)
	}
	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{
		Repo:       repo,
		Registry:   registry,
		PluginHost: host,
		Authz:      testAuthz,
	})
	if err != nil {
		t.Fatalf("new function handler with deps: %v", err)
	}

	resp := doPost(t, functionHandlerWithAdminScope(fh.Routes()), "/ownedFunction", map[string]any{"payload": map[string]any{}})
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", resp.Code, resp.Body.String())
	}
}

func doPost(t *testing.T, h http.Handler, path string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type mockRepo struct {
	data map[string]map[string]map[string]any
}

func newMockRepo() *mockRepo {
	return &mockRepo{data: map[string]map[string]map[string]any{
		"Register": {
			"reg-1":     {"id": "reg-1"},
			"reg-other": {"id": "reg-other"},
		},
	}}
}

func mockEntityFilterEqual(rowVal any, want any) bool {
	rs := mockAnyToComparableString(rowVal)
	ws := mockAnyToComparableString(want)
	return rs == ws
}

func mockAnyToComparableString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%.0f", t)
		}
		return fmt.Sprint(t)
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func mockRowMatchesListFilters(row map[string]any, filters map[string]any) bool {
	if len(filters) == 0 {
		return true
	}
	for k, want := range filters {
		if k == "include_archived" || k == "include_total" || k == "__skip_total" || k == "__full_row" || k == "__fields" {
			continue
		}
		got, ok := row[k]
		if !ok {
			if want == nil {
				continue
			}
			return false
		}
		if !mockEntityFilterEqual(got, want) {
			return false
		}
	}
	return true
}

func (m *mockRepo) List(
	_ context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	bucket := m.data[entity]
	if bucket == nil {
		return []map[string]any{}, 0, nil
	}
	items := make([]map[string]any, 0, len(bucket))
	for _, v := range bucket {
		if mockRowMatchesListFilters(v, filters) {
			items = append(items, v)
		}
	}
	start := int(offset)
	if start > len(items) {
		start = len(items)
	}
	end := start + int(limit)
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], int64(len(items)), nil
}

func (m *mockRepo) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	items, _, err := m.List(ctx, entity, filters, limit, offset)
	return items, err
}

func (m *mockRepo) Count(_ context.Context, entity string, _ map[string]any) (int64, error) {
	bucket := m.data[entity]
	if bucket == nil {
		return 0, nil
	}
	return int64(len(bucket)), nil
}

func (m *mockRepo) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return m.List(ctx, entity, filters, limit, offset)
}

func (m *mockRepo) ListWithCursor(
	_ context.Context,
	entity string,
	_ map[string]any,
	limit int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	items, total, err := m.List(context.Background(), entity, nil, limit, 0)
	return items, total, 0, err
}

func (m *mockRepo) Get(_ context.Context, entity string, id string) (map[string]any, error) {
	if m.data[entity] == nil || m.data[entity][id] == nil {
		return nil, errors.New("not found")
	}
	return m.data[entity][id], nil
}

func (m *mockRepo) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if m.data[entity] == nil {
		m.data[entity] = map[string]map[string]any{}
	}
	id := payload["id"].(string)
	copy := map[string]any{}
	for k, v := range payload {
		copy[k] = v
	}
	m.data[entity][id] = copy
	return copy, nil
}

func (m *mockRepo) Update(_ context.Context, entity string, id string, payload map[string]any) (map[string]any, error) {
	existing, err := m.Get(context.Background(), entity, id)
	if err != nil {
		return nil, err
	}
	for k, v := range payload {
		existing[k] = v
	}
	return existing, nil
}

func (m *mockRepo) Delete(_ context.Context, entity string, id string) (bool, error) {
	if m.data[entity] == nil {
		return false, nil
	}
	_, ok := m.data[entity][id]
	delete(m.data[entity], id)
	return ok, nil
}

func (m *mockRepo) HardDelete(_ context.Context, entity string, id string) (bool, error) {
	return m.Delete(context.Background(), entity, id)
}

func (m *mockRepo) Archive(_ context.Context, entity string, id string, _ string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["archived"] = true
	return row, nil
}

func (m *mockRepo) Restore(_ context.Context, entity string, id string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["archived"] = false
	return row, nil
}

func (m *mockRepo) Void(_ context.Context, entity string, id string, _ string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["voided_at"] = "now"
	row["status"] = "voided"
	return row, nil
}

func (m *mockRepo) Search(
	_ context.Context,
	entity string,
	query string,
	_ []string,
	limit int32,
) ([]map[string]any, error) {
	bucket := m.data[entity]
	out := []map[string]any{}
	q := strings.ToLower(query)
	for _, row := range bucket {
		if strings.Contains(strings.ToLower(row["name"].(string)), q) {
			out = append(out, row)
		}
	}
	if int(limit) < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (m *mockRepo) SearchPage(
	ctx context.Context,
	entity string,
	query string,
	_ []string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	all, err := m.Search(ctx, entity, query, nil, 10000)
	if err != nil {
		return nil, 0, err
	}
	start := int(offset)
	if start > len(all) {
		start = len(all)
	}
	end := start + int(limit)
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], int64(len(all)), nil
}

func (m *mockRepo) SearchPageData(
	_ context.Context,
	entity string,
	query string,
	_ []string,
	limit, offset int32,
) ([]map[string]any, error) {
	all, err := m.Search(context.Background(), entity, query, nil, 1000000)
	if err != nil {
		return nil, err
	}
	start := int(offset)
	if start > len(all) {
		start = len(all)
	}
	end := start + int(limit)
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], nil
}

func (m *mockRepo) SearchCount(_ context.Context, entity string, query string, _ []string) (int64, error) {
	all, err := m.Search(context.Background(), entity, query, nil, 1000000)
	if err != nil {
		return 0, err
	}
	return int64(len(all)), nil
}

func (m *mockRepo) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams, cb func(map[string]any) error) error {
	res, err := m.QueryEntityPage(context.Background(), entity, plugincaps.QueryPageParams{
		Filters:            params.Filters,
		Query:              params.Query,
		SearchFields:       params.SearchFields,
		GroupBy:            params.GroupBy,
		GroupBuckets:       params.GroupBuckets,
		Sort:               params.Sort,
		Limit:              params.Limit,
		Offset:             params.Offset,
		IncludeTotal:       false,
		IncludeTotalGroups: params.IncludeTotalGroups,
	})
	if err != nil {
		return err
	}
	for _, item := range res.Items {
		if err := cb(item); err != nil {
			return err
		}
	}
	return nil
}

func (m *mockRepo) CountEntity(_ context.Context, entity string, params plugincaps.QueryPageParams) (int64, error) {
	rows := m.queryEntityRows(entity, params.Filters, params.Query, params.SearchFields, params.Sort)
	return int64(len(rows)), nil
}

func (m *mockRepo) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	res, err := m.QueryEntityPage(ctx, entity, plugincaps.QueryPageParams{
		Filters: filters,
		Limit:   int32(opts.Limit),
		Offset:  int32(opts.Offset),
	})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

func (m *mockRepo) QueryEntityPage(
	_ context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	rows := m.queryEntityRows(entity, params.Filters, params.Query, params.SearchFields, params.Sort)
	limit := int(params.Limit)
	if limit <= 0 {
		limit = 50
	}
	offset := int(params.Offset)
	if offset < 0 {
		offset = 0
	}

	res := plugincaps.QueryPageResult{
		Items:      []map[string]any{},
		Groups:     map[string][]map[string]any{},
		GroupOrder: []string{},
		GroupBy:    strings.TrimSpace(params.GroupBy),
	}
	if params.IncludeTotal {
		total := int64(len(rows))
		res.Total = &total
	}

	grouped := params.GroupBuckets || strings.TrimSpace(params.GroupBy) != ""
	if !grouped {
		if offset >= len(rows) {
			return res, nil
		}
		end := offset + limit
		if end > len(rows) {
			end = len(rows)
		}
		res.Items = append(res.Items, rows[offset:end]...)
		return res, nil
	}

	groupBy := strings.TrimSpace(params.GroupBy)
	groupMap := map[string][]map[string]any{}
	groupOrder := make([]string, 0)
	for _, row := range rows {
		key := "Ungrouped"
		if groupBy != "" {
			value := strings.TrimSpace(anyToString(row[groupBy]))
			if value != "" {
				key = value
			}
		}
		if _, ok := groupMap[key]; !ok {
			groupOrder = append(groupOrder, key)
		}
		groupMap[key] = append(groupMap[key], row)
	}
	sort.Strings(groupOrder)
	if params.IncludeTotalGroups {
		totalGroups := int64(len(groupOrder))
		res.TotalGroups = &totalGroups
	}
	if offset >= len(groupOrder) {
		return res, nil
	}
	endGroups := offset + limit
	if endGroups > len(groupOrder) {
		endGroups = len(groupOrder)
	}
	visible := groupOrder[offset:endGroups]
	for _, key := range visible {
		res.GroupOrder = append(res.GroupOrder, key)
		res.Groups[key] = append(res.Groups[key], groupMap[key]...)
		res.Items = append(res.Items, groupMap[key]...)
	}
	return res, nil
}

func (m *mockRepo) queryEntityRows(
	entity string,
	filters map[string]any,
	query string,
	searchFields []string,
	sortExpr string,
) []map[string]any {
	bucket := m.data[entity]
	if bucket == nil {
		return []map[string]any{}
	}
	fields := searchFields
	if len(fields) == 0 {
		fields = []string{"name", "title", "code", "status", "id"}
	}
	normalizedQuery := strings.TrimSpace(strings.ToLower(query))
	out := make([]map[string]any, 0, len(bucket))
	for _, row := range bucket {
		if !mockMatchesFilters(row, filters) {
			continue
		}
		if normalizedQuery != "" && !mockMatchesSearch(row, normalizedQuery, fields) {
			continue
		}
		out = append(out, row)
	}
	trimmedSort := strings.TrimSpace(sortExpr)
	if strings.HasPrefix(trimmedSort, "-") {
		field := strings.TrimSpace(strings.TrimPrefix(trimmedSort, "-"))
		if field == "" {
			field = "id"
		}
		sort.SliceStable(out, func(i, j int) bool {
			left := anyToString(out[i][field])
			right := anyToString(out[j][field])
			if left == right {
				return anyToString(out[i]["id"]) < anyToString(out[j]["id"])
			}
			return left > right
		})
		return out
	}
	field := strings.TrimSpace(strings.TrimPrefix(trimmedSort, "+"))
	if field == "" {
		field = "id"
	}
	sort.SliceStable(out, func(i, j int) bool {
		left := anyToString(out[i][field])
		right := anyToString(out[j][field])
		if left == right {
			return anyToString(out[i]["id"]) < anyToString(out[j]["id"])
		}
		return left < right
	})
	return out
}

func mockMatchesFilters(row map[string]any, filters map[string]any) bool {
	for key, expected := range filters {
		if strings.TrimSpace(key) == "" {
			continue
		}
		if anyToString(row[key]) != anyToString(expected) {
			return false
		}
	}
	return true
}

func mockMatchesSearch(row map[string]any, query string, fields []string) bool {
	for _, field := range fields {
		if strings.Contains(strings.ToLower(anyToString(row[field])), query) {
			return true
		}
	}
	return false
}

func anyToString(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func (m *mockRepo) Sum(_ context.Context, entity, column string, _ map[string]any) (float64, error) {
	return 0, nil
}

func (m *mockRepo) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (m *mockRepo) ResolveRegisterHome(_ context.Context, registerID string) (string, string, error) {
	for _, bucket := range m.data {
		if item, ok := bucket[registerID]; ok {
			tid, _ := item["tenant_id"].(string)
			cid, _ := item["company_id"].(string)
			if tid != "" && cid != "" {
				return tid, cid, nil
			}
		}
	}
	return "", "", errors.New("not found")
}

type mockEnablementReader struct {
	enabledPluginsFunc func(ctx context.Context, tenantID string) (map[string]bool, error)
}

func (m *mockEnablementReader) EnabledPlugins(ctx context.Context, tenantID string) (map[string]bool, error) {
	if m.enabledPluginsFunc != nil {
		return m.enabledPluginsFunc(ctx, tenantID)
	}
	return nil, nil
}

func (m *mockEnablementReader) CompanyEnabledPlugins(ctx context.Context, tenantID, companyID string) (map[string]bool, error) {
	if m.enabledPluginsFunc != nil {
		return m.enabledPluginsFunc(ctx, tenantID)
	}
	return nil, nil
}

func TestFunctionGating_PublicAuthFunctionAllowsEmptyTenant(t *testing.T) {
	manifests := []pluginkit.Manifest{
		{
			ID:               "system",
			Title:            "System",
			Version:          "1.0.0",
			Core:             true,
			EnabledByDefault: true,
			Functions:        []string{"checkTenantHostAvailability"},
		},
	}
	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	registry := functions.NewRegistry()
	registry.RegisterFunc("checkTenantHostAvailability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"available": true}, nil
	}, functions.WithAllowAll())

	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{
		Repo:       newMockRepo(),
		Registry:   registry,
		PluginHost: host,
		Authz:      testAuthz,
		Enabled:    &mockEnablementReader{},
	})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}

	// Anonymous / empty-tenant caller hitting the public host-check RPC.
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := tenant.WithScope(r.Context(), tenant.Scope{})
		fh.Routes().ServeHTTP(w, r.WithContext(ctx))
	})
	resp := doPost(t, handler, "/checkTenantHostAvailability", map[string]any{"host": "ahmed"})
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200 for public host check without tenant, got %d: %s", resp.Code, resp.Body.String())
	}
}

func TestFunctionGating_GatedDisabledReturns403(t *testing.T) {
	manifests := []pluginkit.Manifest{
		{
			ID:               "feature_plugin",
			Title:            "Feature Plugin",
			Version:          "1.0.0",
			Core:             false,
			EnabledByDefault: false,
			Functions:        []string{"gatedFunc"},
		},
	}
	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	reader := &mockEnablementReader{
		enabledPluginsFunc: func(ctx context.Context, tenantID string) (map[string]bool, error) {
			return map[string]bool{"feature_plugin": false}, nil
		},
	}

	registry := functions.NewRegistry()
	registry.RegisterFunc("gatedFunc", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"success": true}, nil
	}, functions.WithAllowAll())

	fh, err := NewFunctionHandlerWithDeps(FunctionHandlerDeps{
		Repo:       newMockRepo(),
		Registry:   registry,
		PluginHost: host,
		Authz:      testAuthz,
		Enabled:    reader,
	})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}

	handler := functionHandlerWithScope(fh.Routes(), "admin")
	resp := doPost(t, handler, "/gatedFunc", map[string]any{})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for disabled plugin function, got %d: %s", resp.Code, resp.Body.String())
	}

	reader.enabledPluginsFunc = func(ctx context.Context, tenantID string) (map[string]bool, error) {
		return map[string]bool{"feature_plugin": true}, nil
	}
	resp2 := doPost(t, handler, "/gatedFunc", map[string]any{})
	if resp2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for enabled plugin function, got %d: %s", resp2.Code, resp2.Body.String())
	}
}
