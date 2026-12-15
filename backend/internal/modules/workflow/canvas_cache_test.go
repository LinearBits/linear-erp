package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// documentRows is a result set of the document list query.
type documentRows struct {
	rows [][]any
	next int
}

func (r *documentRows) Close()                                       {}
func (r *documentRows) Err() error                                   { return nil }
func (r *documentRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *documentRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *documentRows) Values() ([]any, error)                       { return nil, nil }
func (r *documentRows) RawValues() [][]byte                          { return nil }
func (r *documentRows) Conn() *pgx.Conn                              { return nil }
func (r *documentRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }
func (r *documentRows) Next() bool {
	r.next++
	return r.next <= len(r.rows)
}

func (r *documentRows) Scan(dest ...any) error {
	row := r.rows[r.next-1]
	if len(dest) != len(row) {
		return errors.New("scan destination count mismatch")
	}
	for i, d := range dest {
		reflect.ValueOf(d).Elem().Set(reflect.ValueOf(row[i]))
	}
	return nil
}

// documentRow is one row of the document list in column order.
func documentRow(id, name, owner, visibility string, updatedAt time.Time) []any {
	return []any{
		id, name, "", "manual", false, updatedAt, updatedAt,
		"automation", "", "draft", "", owner,
		[]byte(`[]`), "", "", "", "",
		"", visibility, false, 0, "",
		(*string)(nil), (*string)(nil), (*string)(nil), (*time.Time)(nil), (*time.Time)(nil), (*time.Time)(nil),
		0, 0, 0,
	}
}

// visibilityPool answers the document list the way the database does: a
// private workflow is returned only to its owner, LIMIT and OFFSET select the
// page, and a count counts every match.
type visibilityPool struct {
	emptyPool
	queries int
	// limit is the LIMIT the last list query bound.
	limit int
	// tables are the rows of the decision-table list.
	tables [][]any
}

// visibleTo returns the workflows the caller of sql may see, newest first.
func (p *visibilityPool) visibleTo(sql string, args []any) [][]any {
	caller := ""
	if strings.Contains(sql, "ws.visibility = 'private'") {
		// The visibility clause binds the calling user after tenant and company.
		caller, _ = args[2].(string)
	}
	now := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	shared := documentRow("wf-shared", "Team reorder", "owner-a", "team", now)
	private := documentRow("wf-private-a", "Owner A draft", "owner-a", "private", now.Add(time.Minute))
	if caller == "" || caller == "owner-a" {
		return [][]any{private, shared}
	}
	return [][]any{shared}
}

func (p *visibilityPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM decision_tables") {
		return &documentRows{rows: p.tables}, nil
	}
	if !strings.Contains(sql, "FROM workflows") {
		return &sliceRows{done: true}, nil
	}
	p.queries++
	rows := p.visibleTo(sql, args)
	// The page is bound as the last two arguments: LIMIT, then OFFSET.
	limit, _ := args[len(args)-2].(int)
	offset, _ := args[len(args)-1].(int)
	p.limit = limit
	rows = rows[min(offset, len(rows)):]
	return &documentRows{rows: rows[:min(limit, len(rows))]}, nil
}

func (p *visibilityPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if !strings.HasPrefix(sql, "SELECT COUNT(*) FROM workflows") {
		return p.emptyPool.QueryRow(ctx, sql, args...)
	}
	total := len(p.visibleTo(sql, args))
	return mockRow{scanFunc: func(dest ...any) error {
		*dest[0].(*int) = total
		return nil
	}}
}

// decisionTableRow is one row of the decision-table list in column order.
func decisionTableRow(id, logicKey, name string, updatedAt time.Time) []any {
	return []any{id, logicKey, name, "", json.RawMessage(nil), "draft", "", int64(1), updatedAt, updatedAt}
}

func documentIDs(page workflowcanvas.CanvasDocumentsPage) []string {
	ids := make([]string, 0, len(page.Documents))
	for _, d := range page.Documents {
		ids = append(ids, d.ID)
	}
	return ids
}

// Two users of one company ask for the unfiltered document list one after the
// other. Each must get the list their own visibility allows: the owner's
// private workflow must not reach the other user, and the other user's list
// must not hide it from the owner afterwards.
func TestCanvasDocuments_NeverServesOneUsersListToAnother(t *testing.T) {
	pool := &visibilityPool{}
	svc := &Service{repo: NewRepository(pool)}
	as := func(userID string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1",
			UserID: userID, Role: "cashier",
		})
	}
	list := func(userID string) []string {
		t.Helper()
		page, err := svc.CanvasDocuments(as(userID), workflowcanvas.CanvasDocumentsFilter{})
		if err != nil {
			t.Fatalf("CanvasDocuments(%s): %v", userID, err)
		}
		return documentIDs(page)
	}

	ownerFirst := list("owner-a")
	other := list("user-b")
	ownerAgain := list("owner-a")

	if want := []string{"wf-private-a", "wf-shared"}; !reflect.DeepEqual(ownerFirst, want) {
		t.Fatalf("owner's list = %v, want %v", ownerFirst, want)
	}
	if want := []string{"wf-shared"}; !reflect.DeepEqual(other, want) {
		t.Fatalf("another user's list = %v, want %v: the owner's private workflow leaked", other, want)
	}
	if !reflect.DeepEqual(ownerAgain, ownerFirst) {
		t.Fatalf("owner's list after another user's request = %v, want %v", ownerAgain, ownerFirst)
	}
	if pool.queries != 3 {
		t.Fatalf("document queries = %d, want one per request", pool.queries)
	}
}

func TestCanvasDocuments_PageAndMeta(t *testing.T) {
	pool := &visibilityPool{}
	svc := &Service{repo: NewRepository(pool)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1"})

	all, err := svc.CanvasDocuments(ctx, workflowcanvas.CanvasDocumentsFilter{})
	if err != nil {
		t.Fatalf("CanvasDocuments: %v", err)
	}
	if all.Meta.Total != 2 || all.Meta.Page != 1 || all.Meta.Size != 2 {
		t.Fatalf("unpaged meta = %+v, want total 2 on a single page", all.Meta)
	}
	doc := all.Documents[0]
	if doc.Sharing == nil || doc.Sharing.Visibility != "private" || doc.OwnerID != "owner-a" || doc.LastRun != nil {
		t.Fatalf("document = %+v, want owner, sharing summary and no last run", doc)
	}

	paged, err := svc.CanvasDocuments(ctx, workflowcanvas.CanvasDocumentsFilter{Page: 3, Size: 20})
	if err != nil {
		t.Fatalf("CanvasDocuments paged: %v", err)
	}
	if paged.Meta.Page != 3 || paged.Meta.Size != 20 || paged.Meta.Total != 2 {
		t.Fatalf("paged meta = %+v, want the requested page and size with the total", paged.Meta)
	}
}

// The page number comes from the query string. Whatever it is, the answer is
// that page: one past the end is empty and still reports the total. A page
// number whose offset does not fit an int used to wrap around, which served
// page 1 under the requested page number.
func TestCanvasDocuments_PagePastTheEndIsEmpty(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1"})
	cases := []struct {
		name       string
		page, size int
		want       []string
	}{
		{name: "first page", page: 1, size: 1, want: []string{"wf-private-a"}},
		{name: "last page", page: 2, size: 1, want: []string{"wf-shared"}},
		{name: "one past the end", page: 3, size: 1, want: []string{}},
		{name: "largest page the parser passes on", page: math.MaxInt32, size: 200, want: []string{}},
		{name: "offset beyond an int", page: math.MaxInt, size: 200, want: []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{repo: NewRepository(&visibilityPool{})}
			got, err := svc.CanvasDocuments(ctx, workflowcanvas.CanvasDocumentsFilter{Page: tc.page, Size: tc.size})
			if err != nil {
				t.Fatalf("CanvasDocuments: %v", err)
			}
			if ids := documentIDs(got); !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("documents = %v, want %v", ids, tc.want)
			}
			if got.Meta.Total != 2 || got.Meta.Page != tc.page || got.Meta.Size != tc.size {
				t.Fatalf("meta = %+v, want total 2 on page %d of size %d", got.Meta, tc.page, tc.size)
			}
		})
	}
}

// With kind=decision_table the workflows and the table-only rules are merged
// and paged here. A page number whose offset does not fit an int used to
// become a negative slice bound: a panic reachable from the query string.
func TestCanvasDocuments_WithTables_Pages(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1"})
	// The table was edited between the two workflows.
	tableUpdatedAt := time.Date(2026, 10, 5, 9, 0, 30, 0, time.UTC)
	cases := []struct {
		name       string
		page, size int
		want       []string
		// wantLimit is how many workflows the page may read at most.
		wantLimit int
	}{
		{name: "first page", page: 1, size: 1, want: []string{"wf-private-a"}, wantLimit: 1},
		{name: "the table sorts between the workflows", page: 2, size: 1, want: []string{"dt-pricing"}, wantLimit: 2},
		{name: "last page", page: 3, size: 1, want: []string{"wf-shared"}, wantLimit: 3},
		{name: "two per page", page: 2, size: 2, want: []string{"wf-shared"}, wantLimit: 4},
		{name: "one past the end", page: 4, size: 1, want: []string{}, wantLimit: 4},
		{name: "largest page the parser passes on", page: math.MaxInt32, size: 200, want: []string{}, wantLimit: canvasDocsMaxUnpaged},
		{name: "offset beyond an int", page: math.MaxInt, size: 200, want: []string{}, wantLimit: canvasDocsMaxUnpaged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := &visibilityPool{tables: [][]any{decisionTableRow("dt-pricing", "pricing.resolve", "Pricing", tableUpdatedAt)}}
			svc := &Service{repo: NewRepository(pool)}
			got, err := svc.CanvasDocuments(ctx, workflowcanvas.CanvasDocumentsFilter{
				Kinds: []string{"workflow", "decision_table"}, Page: tc.page, Size: tc.size,
			})
			if err != nil {
				t.Fatalf("CanvasDocuments: %v", err)
			}
			if ids := documentIDs(got); !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("documents = %v, want %v", ids, tc.want)
			}
			if got.Meta.Total != 3 || got.Meta.Page != tc.page || got.Meta.Size != tc.size {
				t.Fatalf("meta = %+v, want total 3 on page %d of size %d", got.Meta, tc.page, tc.size)
			}
			if pool.limit != tc.wantLimit {
				t.Fatalf("workflows read = at most %d, want %d: a page needs only the workflows up to its end", pool.limit, tc.wantLimit)
			}
		})
	}
}

// The request as it arrives: the query string is parsed and handed to the
// service. A page number no list can reach is a page past the end of both
// branches of the list, answered like any other one.
func TestCanvasDocuments_HugePageInTheQueryString(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "11111111-1111-1111-1111-111111111111", CompanyID: "company-1"})
	cases := []struct {
		name, query string
		wantTotal   int
	}{
		{name: "workflows", query: "size=200&page=9223372036854775807", wantTotal: 2},
		{name: "workflows and tables", query: "kind=workflow,decision_table&size=200&page=9223372036854775807", wantTotal: 3},
		{name: "page beyond any int", query: "kind=workflow,decision_table&size=200&page=99999999999999999999", wantTotal: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values, err := url.ParseQuery(tc.query)
			if err != nil {
				t.Fatalf("parse %q: %v", tc.query, err)
			}
			pool := &visibilityPool{tables: [][]any{decisionTableRow("dt-pricing", "pricing.resolve", "Pricing", time.Date(2026, 10, 5, 9, 0, 30, 0, time.UTC))}}
			svc := &Service{repo: NewRepository(pool)}
			got, err := svc.CanvasDocuments(ctx, workflowcanvas.ParseCanvasDocumentsFilter(values))
			if err != nil {
				t.Fatalf("CanvasDocuments: %v", err)
			}
			if len(got.Documents) != 0 {
				t.Fatalf("documents = %v, want none on a page past the end", documentIDs(got))
			}
			if want := (wftypes.ListWorkflowsMeta{Total: tc.wantTotal, Page: math.MaxInt32, Size: 200}); got.Meta != want {
				t.Fatalf("meta = %+v, want %+v", got.Meta, want)
			}
		})
	}
}
