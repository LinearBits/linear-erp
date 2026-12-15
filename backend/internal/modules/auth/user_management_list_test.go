package auth

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type getUsersRepo struct {
	stubUserRepo
	filter *types.UserListFilter
}

func (r *getUsersRepo) ListUsers(_ context.Context, filter types.UserListFilter) ([]types.User, int64, error) {
	r.filter = &filter
	return nil, 0, nil
}

func TestGetUsers_nonPlatformAdminWithCompany_listsCompanyMembers(t *testing.T) {
	repo := &getUsersRepo{}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), repo, jwtMgr), repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		Role:      "company_admin",
	})
	_, err := svc.Users.GetUsers(ctx, types.GetUsersRequest{
		Page: 1, Size: 20, Query: " laila ", Filters: map[string]any{"status": "active"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.filter == nil || repo.filter.CompanyID != "c1" || repo.filter.TenantID != "t1" {
		t.Fatalf("filter: got %+v", repo.filter)
	}
	if repo.filter.Query != "laila" || repo.filter.Status != "active" {
		t.Fatalf("search terms not passed: got %+v", repo.filter)
	}
	if repo.filter.Limit != 20 || repo.filter.Offset != 0 {
		t.Fatalf("page: got %+v", repo.filter)
	}
}

func TestGetUsers_platformAdminWithCompany_stillListsWholeTenant(t *testing.T) {
	repo := &getUsersRepo{}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)
	svc := NewServices(testDeps(newStubEntityRepo(), repo, jwtMgr), repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		Role:      "platform_admin",
	})
	_, err := svc.Users.GetUsers(ctx, types.GetUsersRequest{Page: 1, Size: 20})
	if err != nil {
		t.Fatal(err)
	}
	if repo.filter == nil || repo.filter.CompanyID != "" {
		t.Fatalf("expected a tenant-wide list for platform_admin, got %+v", repo.filter)
	}
}

func TestGetPlatformUsers_requiresPlatformAdmin(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &getUsersRepo{}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		Role:     "tenant_admin",
		UserID:   "u-tenant-admin",
	})
	if _, err := svc.Users.GetPlatformUsers(ctx, types.GetPlatformUsersRequest{Page: 1, Size: 20}); err == nil {
		t.Fatal("expected platform admin guard to reject tenant admin")
	}
}

func TestGetPlatformUsers_filtersAndPaginates(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed(
		"UserRole",
		map[string]any{
			"id":           "ur1",
			"auth_user_id": "u-platform-active",
			"role_type":    "platform_admin",
			"is_active":    true,
			"deleted_at":   nil,
			"company_id":   nil,
			"tenant_id":    nil,
		},
		map[string]any{
			"id":           "ur2",
			"auth_user_id": "u-platform-inactive",
			"role_type":    "platform_admin",
			"is_active":    true,
			"deleted_at":   nil,
			"company_id":   nil,
			"tenant_id":    nil,
		},
		map[string]any{
			"id":           "ur3",
			"auth_user_id": "u-tenant-only",
			"role_type":    "tenant_admin",
			"is_active":    true,
		},
	)
	// Deactivation sets status; is_active keeps its column default.
	repo.Seed(
		"User",
		map[string]any{
			"id":         "u-platform-active",
			"email":      "active-platform@example.com",
			"full_name":  "Platform Active",
			"avatar_url": "https://cdn.example.com/active.png",
			"status":     "active",
			"is_active":  true,
			"tenant_id":  "t1",
			"company_id": "c1",
		},
		map[string]any{
			"id":        "u-platform-inactive",
			"email":     "inactive-platform@example.com",
			"full_name": "Platform Inactive",
			"status":    "inactive",
			"is_active": true,
		},
		map[string]any{
			"id":        "u-tenant-only",
			"email":     "tenant-admin@example.com",
			"full_name": "Tenant Admin",
			"status":    "active",
			"is_active": true,
		},
	)
	repo.ListFilterFunc = func(entity string, filters map[string]any, items []map[string]any) []map[string]any {
		// The mock repository hands over the normalized entity key.
		switch entity {
		case "userrole":
			roleInRaw, _ := filters["role_type"].(map[string]any)
			roleIn, _ := roleInRaw["$in"].([]any)
			allowed := map[string]struct{}{}
			for _, v := range roleIn {
				allowed[strings.TrimSpace(strings.ToLower(v.(string)))] = struct{}{}
			}
			out := make([]map[string]any, 0, len(items))
			for _, it := range items {
				if filters["is_active"] == true && it["is_active"] != true {
					continue
				}
				role := strings.TrimSpace(strings.ToLower(it["role_type"].(string)))
				if _, ok := allowed[role]; !ok {
					continue
				}
				out = append(out, it)
			}
			return out
		case "user":
			idInRaw, _ := filters["id"].(map[string]any)
			idIn, _ := idInRaw["$in"].([]any)
			allowed := map[string]struct{}{}
			for _, v := range idIn {
				allowed[strings.TrimSpace(v.(string))] = struct{}{}
			}
			out := make([]map[string]any, 0, len(items))
			for _, it := range items {
				id := strings.TrimSpace(it["id"].(string))
				if _, ok := allowed[id]; ok && userStatusMatches(filters["status"], it["status"]) {
					out = append(out, leanUserListRow(it, filters["__fields"]))
				}
			}
			return out
		default:
			return items
		}
	}

	userRepo := &getUsersRepo{}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		Role:      "platform_admin",
		UserID:    "u-platform-root",
		TenantID:  "some-selected-tenant",
		CompanyID: "some-selected-company",
	})
	res, err := svc.Users.GetPlatformUsers(ctx, types.GetPlatformUsersRequest{
		Query:   "platform",
		Filters: map[string]any{"status": "active"},
		Page:    1,
		Size:    1,
	})
	if err != nil {
		t.Fatalf("GetPlatformUsers should succeed: %v", err)
	}
	if res.Total != 1 {
		t.Fatalf("expected total=1 after filtering, got %d", res.Total)
	}
	if len(res.Items) != 1 {
		t.Fatalf("expected one paged item, got %d", len(res.Items))
	}
	if got := res.Items[0].ID; got != "u-platform-active" {
		t.Fatalf("expected platform active user, got %v", got)
	}
	if got := res.Items[0].AvatarURL; got != "https://cdn.example.com/active.png" {
		t.Fatalf("avatar_url = %q, want the stored one", got)
	}

	for _, query := range []string{"", "platform"} {
		res, err = svc.Users.GetPlatformUsers(ctx, types.GetPlatformUsersRequest{
			Query: query, Filters: map[string]any{"status": "inactive"}, Page: 1, Size: 20,
		})
		if err != nil || len(res.Items) != 1 || res.Items[0].ID != "u-platform-inactive" {
			t.Fatalf("inactive filter (query %q): items=%+v err=%v, want the deactivated operator", query, res.Items, err)
		}
	}
}

// userStatusMatches applies a status filter ("x" or {"$ne": "x"}) the way the
// entity repository does.
func userStatusMatches(filter, status any) bool {
	switch f := filter.(type) {
	case nil:
		return true
	case map[string]any:
		return status != f["$ne"]
	default:
		return status == f
	}
}

// leanUserListRow projects a User row the way the entity repository lists it:
// the requested __fields, or by default the lean columns (no avatar_url).
func leanUserListRow(row map[string]any, requested any) map[string]any {
	columns, _ := requested.([]string)
	if len(columns) == 0 {
		columns = []string{
			"id", "tenant_id", "default_company_id", "email", "full_name", "status",
			"employee_id", "last_login_at", "created_at", "updated_at", "is_active",
		}
	}
	out := make(map[string]any, len(columns))
	for _, column := range columns {
		if value, ok := row[column]; ok {
			out[column] = value
		}
	}
	return out
}

func TestGetUser_Success(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u1": {
				ID:       "u1",
				Email:    "test@example.com",
				FullName: "Test User",
				Status:   "active",
			},
		},
	}
	jwtMgr := platformauth.NewJWTManager("test-secret", 0)

	svc := NewServices(testDeps(crud.NewCRUDPort(repo), userRepo, jwtMgr), userRepo)

	ctx := context.Background()
	req := types.GetUserRequest{UserID: "u1"}

	user, err := svc.Users.GetUser(ctx, req)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if user.ID != "u1" {
		t.Errorf("expected user ID u1, got %q", user.ID)
	}
	if user.Email != "test@example.com" {
		t.Errorf("expected email test@example.com, got %q", user.Email)
	}
}

func TestGetUser_MissingUserID(t *testing.T) {
	svc := NewServices(testDeps(newStubEntityRepo(), &stubUserRepo{}, nil), &stubUserRepo{})

	_, err := svc.Users.GetUser(context.Background(), types.GetUserRequest{})
	if err == nil {
		t.Fatal("expected error for missing user_id")
	}
}
