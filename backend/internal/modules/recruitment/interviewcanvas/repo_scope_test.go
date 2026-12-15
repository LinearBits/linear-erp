package interviewcanvas

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scopedInterviewPool struct {
	db.Pool
	query string
	args  []any
}

var errScopeQuery = errors.New("captured scoped query")

type scopeQueryRow struct{}

func (scopeQueryRow) Scan(...any) error { return errScopeQuery }
func (p *scopedInterviewPool) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	p.query, p.args = query, args
	return nil, errScopeQuery
}
func (p *scopedInterviewPool) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	p.query, p.args = query, args
	return scopeQueryRow{}
}

func TestInterviewRepositoryBindsCompanyToEveryStaffReadAndMutation(t *testing.T) {
	operations := map[string]func(context.Context, *Repository){
		"list": func(ctx context.Context, repo *Repository) { _, _ = repo.ListPage(ctx, 50, 0) },
		"application": func(ctx context.Context, repo *Repository) {
			_, _ = repo.ApplicationInScope(ctx, "application")
		},
		"get": func(ctx context.Context, repo *Repository) { _, _ = repo.Get(ctx, "session") },
		"update": func(ctx context.Context, repo *Repository) {
			notes := "private"
			_, _ = repo.Update(ctx, "session", UpdatePatch{Notes: &notes})
		},
		"end":    func(ctx context.Context, repo *Repository) { _, _ = repo.End(ctx, "session") },
		"reopen": func(ctx context.Context, repo *Repository) { _, _ = repo.Reopen(ctx, "session") },
		"rotate": func(ctx context.Context, repo *Repository) { _, _ = repo.RotateToken(ctx, "session", "new-token") },
	}
	companyPredicate := regexp.MustCompile(`COALESCE\(company_id, ''\) = \$(\d+)`)
	tenantPredicate := regexp.MustCompile(`tenant_id = \$(\d+)`)
	for name, operation := range operations {
		for _, company := range []string{"company-a", "company-b", ""} {
			t.Run(name+"/"+company, func(t *testing.T) {
				pool := &scopedInterviewPool{}
				ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant", CompanyID: company})
				operation(ctx, NewRepository(pool))
				for label, check := range map[string]struct {
					pattern  *regexp.Regexp
					expected string
				}{
					"company": {companyPredicate, company}, "tenant": {tenantPredicate, "tenant"},
				} {
					match := check.pattern.FindStringSubmatch(pool.query)
					if len(match) != 2 {
						t.Fatalf("%s predicate missing from query: %s", label, pool.query)
					}
					index, _ := strconv.Atoi(match[1])
					if index < 1 || index > len(pool.args) || pool.args[index-1] != check.expected {
						t.Fatalf("%s predicate bound incorrectly: %v", label, pool.args)
					}
				}
			})
		}
	}
}

func TestInterviewRepositoryPageKeepsScopeAndStableOrder(t *testing.T) {
	pool := &scopedInterviewPool{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant", CompanyID: "company-b"})
	_, _ = NewRepository(pool).ListPage(ctx, 50, 200)
	if len(pool.args) != 4 || pool.args[0] != "tenant" || pool.args[1] != "company-b" || pool.args[2] != 51 || pool.args[3] != 200 {
		t.Fatalf("page lost scope or bound incorrect paging: %v", pool.args)
	}
	if !strings.Contains(pool.query, "ORDER BY created_at DESC, id DESC") {
		t.Fatalf("page order is not deterministic: %s", pool.query)
	}
}

type existsRow struct{ ok bool }

func (r existsRow) Scan(dest ...any) error {
	*(dest[0].(*bool)) = r.ok
	return nil
}

type applicationLookupPool struct {
	db.Pool
	exists  bool
	queries []string
}

func (p *applicationLookupPool) QueryRow(_ context.Context, query string, _ ...any) pgx.Row {
	p.queries = append(p.queries, query)
	if strings.Contains(query, "job_applications") {
		return existsRow{ok: p.exists}
	}
	return scopeQueryRow{}
}

func TestCreateSessionRejectsApplicationOutsideCompany(t *testing.T) {
	pool := &applicationLookupPool{}
	h := &Handler{repo: NewRepository(pool)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant", CompanyID: "company"})
	req := httptest.NewRequest(http.MethodPost, "/interview-canvas/sessions",
		strings.NewReader(`{"title":"Interview","job_application_id":"other-company-app"}`)).WithContext(ctx)
	resp := httptest.NewRecorder()
	h.CreateSession(resp, req)
	if resp.Code != http.StatusUnprocessableEntity && resp.Code != http.StatusBadRequest {
		t.Fatalf("expected validation failure, got %d: %s", resp.Code, resp.Body.String())
	}
	for _, q := range pool.queries {
		if strings.Contains(q, "INSERT") {
			t.Fatal("session was inserted for a foreign application")
		}
	}
}
