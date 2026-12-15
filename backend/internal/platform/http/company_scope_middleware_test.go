package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// MockDBTX is a mock for dbgen.DBTX.
type MockDBTX struct {
	mock.Mock
}

func (m *MockDBTX) Exec(ctx context.Context, q string, args ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (m *MockDBTX) Query(ctx context.Context, q string, args ...interface{}) (pgx.Rows, error) {
	callArgs := []interface{}{ctx, q}
	callArgs = append(callArgs, args...)
	called := m.Called(callArgs...)

	var rows pgx.Rows
	if called.Get(0) != nil {
		rows = called.Get(0).(pgx.Rows)
	}
	return rows, called.Error(1)
}

func (m *MockDBTX) QueryRow(ctx context.Context, q string, args ...interface{}) pgx.Row {
	return m.Called(ctx, q, args).Get(0).(pgx.Row)
}

// MockRow is a mock for pgx.Row.
type MockRow struct {
	mock.Mock
}

func (m *MockRow) Scan(dest ...interface{}) error {
	args := m.Called(dest...)
	if len(dest) > 0 {
		if count, ok := dest[0].(*int64); ok {
			*count = args.Get(0).(int64)
		}
		if allowed, ok := dest[0].(*bool); ok {
			*allowed = args.Get(0).(bool)
		}
	}
	return args.Error(1)
}

func TestValidateCompanyScope_Security(t *testing.T) {
	mockDB := new(MockDBTX)
	queries := dbgen.New(mockDB)

	handler := ValidateCompanyScope(queries)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("Allowed access", func(t *testing.T) {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t1",
			CompanyID: "c1",
			UserID:    "u1",
		})
		req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr := httptest.NewRecorder()

		mockRow := new(MockRow)
		mockRow.On("Scan", mock.Anything).Return(true, nil)
		mockDB.On("QueryRow", mock.Anything, mock.MatchedBy(func(q string) bool {
			return true // CheckUserCompanyAccess query
		}), mock.Anything, mock.Anything).Return(mockRow).Once()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		mockDB.AssertExpectations(t)
	})

	t.Run("Forbidden access", func(t *testing.T) {
		clearCompanyAccessCache()

		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t1",
			CompanyID: "c2",
			UserID:    "u2",
		})
		req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr := httptest.NewRecorder()

		mockRow := new(MockRow)
		mockRow.On("Scan", mock.Anything).Return(false, nil)
		mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(mockRow).Once()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), `"code":"company_scope_mismatch"`)
	})

	t.Run("Company-scoped entity requires company context", func(t *testing.T) {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "t1",
			UserID:   "u-missing-company",
		})
		req := httptest.NewRequest("GET", "/api/v1/entities/Product", nil).WithContext(ctx)
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "company scope is required")
	})

	t.Run("Platform admin bypass", func(t *testing.T) {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "", // platform_admin with no tenant
			CompanyID: "c3",
			UserID:    "u3",
			Role:      "platform_admin",
		})
		req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr := httptest.NewRecorder()

		// No DB calls expected
		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("Platform admin impersonation bypass when tenant is selected", func(t *testing.T) {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:         "t1",
			CompanyID:        "c-unassigned",
			UserID:           "u-bootstrap",
			Role:             "platform_admin",
			ImpersonatorID:   "platform-actor",
			ImpersonatorRole: "platform_admin",
		})
		req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("Tenant-bound platform admin does not bypass company access", func(t *testing.T) {
		clearCompanyAccessCache()
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t1",
			CompanyID: "c-denied",
			UserID:    "u-bound-platform",
			Role:      "platform_admin",
		})
		req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr := httptest.NewRecorder()

		mockRow := new(MockRow)
		mockRow.On("Scan", mock.Anything).Return(false, nil)
		mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(mockRow).Once()

		handler.ServeHTTP(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
	})

	t.Run("Caching works", func(t *testing.T) {
		userID := "u4"
		companyID := "c4"
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t1",
			CompanyID: companyID,
			UserID:    userID,
		})

		// First call - DB query
		req1 := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr1 := httptest.NewRecorder()
		mockRow := new(MockRow)
		mockRow.On("Scan", mock.Anything).Return(true, nil)
		mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(mockRow).Once()

		handler.ServeHTTP(rr1, req1)
		assert.Equal(t, http.StatusOK, rr1.Code)

		// Second call - No DB query (cached)
		req2 := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr2 := httptest.NewRecorder()
		handler.ServeHTTP(rr2, req2)
		assert.Equal(t, http.StatusOK, rr2.Code)

		mockDB.AssertExpectations(t)
	})

	t.Run("Cache key isolates tenant decisions", func(t *testing.T) {
		userID := "u5"
		companyID := "c5"

		clearCompanyAccessCache()

		allowedCtx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t-allow",
			CompanyID: companyID,
			UserID:    userID,
		})
		deniedCtx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t-deny",
			CompanyID: companyID,
			UserID:    userID,
		})

		allowedRow := new(MockRow)
		allowedRow.On("Scan", mock.Anything).Return(true, nil)
		deniedRow := new(MockRow)
		deniedRow.On("Scan", mock.Anything).Return(false, nil)

		mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(allowedRow).Once()
		mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(deniedRow).Once()

		allowedReq := httptest.NewRequest("GET", "/", nil).WithContext(allowedCtx)
		allowedResp := httptest.NewRecorder()
		handler.ServeHTTP(allowedResp, allowedReq)
		assert.Equal(t, http.StatusOK, allowedResp.Code)

		deniedReq := httptest.NewRequest("GET", "/", nil).WithContext(deniedCtx)
		deniedResp := httptest.NewRecorder()
		handler.ServeHTTP(deniedResp, deniedReq)
		assert.Equal(t, http.StatusForbidden, deniedResp.Code)
	})

	t.Run("Whitelisted paths bypass", func(t *testing.T) {
		// Mock DB setup (not expected to be called)
		mockDB := new(MockDBTX)
		queries := dbgen.New(mockDB)
		handler := ValidateCompanyScope(queries)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		// Request for whitelisted /auth/me with "invalid" company scope
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t1",
			CompanyID: "c-forbidden",
			UserID:    "u1",
		})

		// 1. Exact path
		req1 := httptest.NewRequest("GET", "/auth/me", nil).WithContext(ctx)
		rr1 := httptest.NewRecorder()
		handler.ServeHTTP(rr1, req1)
		assert.Equal(t, http.StatusOK, rr1.Code)

		// 2. /api/v1 prefix
		req2 := httptest.NewRequest("PATCH", "/api/v1/auth/me", nil).WithContext(ctx)
		rr2 := httptest.NewRecorder()
		handler.ServeHTTP(rr2, req2)
		assert.Equal(t, http.StatusOK, rr2.Code)

		// 3. Platform function
		req3 := httptest.NewRequest("POST", "/api/v1/functions/getUserCompanies", nil).WithContext(ctx)
		rr3 := httptest.NewRecorder()
		handler.ServeHTTP(rr3, req3)
		assert.Equal(t, http.StatusOK, rr3.Code)

		// 4. Subpath match (non-entity)
		req4 := httptest.NewRequest("GET", "/auth/me/extra", nil).WithContext(ctx)
		rr4 := httptest.NewRecorder()
		handler.ServeHTTP(rr4, req4)
		assert.Equal(t, http.StatusOK, rr4.Code)

		mockDB.AssertExpectations(t)
	})

	t.Run("ClearCompanyAccessCache", func(t *testing.T) {
		userID := "u-inv-co"
		companyID := "c-inv"

		// Pre-populate cache
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID:  "t1",
			CompanyID: companyID,
			UserID:    userID,
		})

		req1 := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr1 := httptest.NewRecorder()
		mockRow := new(MockRow)
		mockRow.On("Scan", mock.Anything).Return(true, nil)
		mockDB.On("QueryRow", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(mockRow).
			Twice()
			// Second query expected after invalidation

		handler.ServeHTTP(rr1, req1)
		assert.Equal(t, http.StatusOK, rr1.Code)

		// A role-assignment change clears every cached decision.
		clearCompanyAccessCache()

		// Should trigger DB query again
		req2 := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
		rr2 := httptest.NewRecorder()
		handler.ServeHTTP(rr2, req2)
		assert.Equal(t, http.StatusOK, rr2.Code)

		mockDB.AssertExpectations(t)
	})
}

func TestIsCompanyScopeWhitelisted_TrackSession(t *testing.T) {
	cases := []struct {
		path     string
		pathNorm string
	}{
		{"/api/v1/functions/trackSession", "/functions/trackSession"},
		{"/functions/trackSession", "/functions/trackSession"},
	}
	for _, tc := range cases {
		if !isCompanyScopeWhitelisted(tc.path, tc.pathNorm) {
			t.Fatalf("expected trackSession path whitelisted: %s", tc.pathNorm)
		}
	}
}

func TestEntityRouteClassification_AllowsPlatformSuperuserForSystemSetting(t *testing.T) {
	c := entityRouteClassification{
		name:   "SystemSetting",
		path:   "/api/v1/entities/SystemSetting",
		valid:  true,
		scoped: true,
	}
	if !c.allowsPlatformSuperuserWithoutTenant("/api/v1/entities/SystemSetting") {
		t.Fatal("expected platform superuser bypass for systemsetting")
	}
}
