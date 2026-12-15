package http

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestListProjection(t *testing.T) {
	owner := []string{"created_by", "created_by_id", "user_id"}
	leanOrders := repository.DefaultListColumns("SalesOrder")
	for name, tc := range map[string]struct {
		entity                  string
		requested, scopeColumns []string
		projection, scopeOnly   []string
	}{
		"sees every row, default columns":        {"SalesOrder", nil, nil, nil, nil},
		"sees every row, named columns":          {"SalesOrder", []string{"id", "status"}, nil, []string{"id", "status"}, nil},
		"own records, default lean columns":      {"SalesOrder", nil, owner, append(slices.Clone(leanOrders), owner...), owner},
		"own records, a lean column is the key":  {"Employee", nil, owner, append(slices.Clone(repository.DefaultListColumns("Employee")), "created_by", "created_by_id"), []string{"created_by", "created_by_id"}},
		"own records, whole rows":                {"Expense", nil, owner, nil, nil},
		"own records, named columns":             {"Expense", []string{"id", "status"}, owner, []string{"id", "status", "created_by", "created_by_id", "user_id"}, owner},
		"own records, the owner asked for":       {"SalesOrder", []string{"id", " Created_By "}, owner, []string{"id", " Created_By ", "created_by_id", "user_id"}, []string{"created_by_id", "user_id"}},
		"own customer, the key is a lean column": {"Invoice", nil, []string{"customer_id"}, nil, nil},
		"own company, always selected":           {"SalesOrder", []string{"status"}, []string{"company_id"}, []string{"status"}, nil},
		"nobody's, always selected":              {"SalesOrder", []string{"status"}, []string{"id"}, []string{"status"}, nil},
	} {
		projection, scopeOnly := listProjection(tc.entity, tc.requested, tc.scopeColumns)
		if !slices.Equal(projection, tc.projection) || !slices.Equal(scopeOnly, tc.scopeOnly) {
			t.Errorf("%s: selects %v and removes %v, want %v and %v", name, projection, scopeOnly, tc.projection, tc.scopeOnly)
		}
	}
}

func entityHandlerAs(repo repository.EntityRepository, role string) http.Handler {
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "test-user", Role: role}
		ctx := platformhttp.WithClaimsForTest(tenant.WithScope(r.Context(), scope), &platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role})
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// A sales rep sees the sales orders it created. The list is filtered by the
// owner in the query and each row is checked again on the way out, but the
// columns a list selects had no owner in them, so the check dropped every row.
// The list selects the owner for the check and takes it out of the rows
// afterwards; a role that sees every row is asked nothing new.
func TestEntityHandler_List_OwnRecordsPassTheRowCheckAndKeepTheirShape(t *testing.T) {
	repo := &listRecordingRepo{mockRepo: newMockRepo()}
	for id, owner := range map[string]string{"so-own": "test-user", "so-other": "another-user"} {
		_, _ = repo.Create(t.Context(), "SalesOrder", map[string]any{
			"id": id, "tenant_id": "test-tenant", "company_id": "test-company", "order_number": id, "status": "pending", "created_by": owner,
		})
	}
	// list returns the rows and the filters the repository was listed with.
	list := func(role string, fields ...string) ([]map[string]any, map[string]any) {
		t.Helper()
		repo.listed = nil
		body := map[string]any{"filters": map[string]any{}, "response_mode": "paginated", "count_mode": "exact", "page": 1, "size": 10}
		if len(fields) > 0 {
			body["fields"] = fields
		}
		resp := doEntityPost(t, entityHandlerAs(repo, role), "/SalesOrder/filter", body)
		var decoded struct {
			Data struct {
				Items []map[string]any `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil || resp.Code != http.StatusOK || len(repo.listed) != 1 {
			t.Fatalf("list as %s: status %d, %d repository list(s): %s", role, resp.Code, len(repo.listed), resp.Body.String())
		}
		return decoded.Data.Items, repo.listed[0]
	}
	keys := func(row map[string]any) []string { return slices.Sorted(maps.Keys(row)) }

	rows, filters := list("sales_rep")
	if len(rows) != 1 || rows[0]["id"] != "so-own" {
		t.Fatalf("a sales rep got %v, want its own order", rows)
	}
	if selected, _ := filters["__fields"].([]string); !slices.Contains(selected, "created_by") || !slices.Contains(selected, "order_number") {
		t.Fatalf("the list selected %v, want the default columns and the owner", filters["__fields"])
	}
	if _, has := rows[0]["created_by"]; has {
		t.Fatalf("the row carries the owner, which was selected for the check alone: %v", keys(rows[0]))
	}
	if rows, _ := list("sales_rep", "id", "created_by"); len(rows) != 1 || rows[0]["created_by"] != "test-user" {
		t.Fatalf("a sales rep asking for the owner got %v, want its order with the owner", rows)
	}

	// A role that sees every row: the repository is asked what it always was.
	rows, filters = list("admin")
	if _, projected := filters["__fields"]; projected || len(rows) != 2 {
		t.Fatalf("an admin's list selected %v and returned %d row(s), want no projection and both orders", filters["__fields"], len(rows))
	}
	if _, filters = list("admin", "id", "status"); !slices.Equal(filters["__fields"].([]string), []string{"id", "status"}) {
		t.Fatalf("an admin's list selected %v, want the columns it named", filters["__fields"])
	}
}
