package crud

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The CRUD service is the one boundary that strips secrets: every row it
// hands out, every event it publishes and every revision snapshot it stores is
// free of SecretFields, so neither the entity API nor a function returning its
// rows can leak one.
func TestCRUDService_NeverReturnsSecretFields(t *testing.T) {
	repo, outbox := testutil.NewMockEntityRepository(), &lifecycleOutbox{}
	svc := NewCRUDService(EntityConfig{
		EntityName: "Employee", Module: "test", EnableRevision: true,
		Archivable: true, Voidable: true,
	}, NewCRUDPort(repo), nil, nil, outbox, testutil.NoOpTxManager{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})

	row := func(id string) map[string]any {
		return map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "name": "Pat " + id, "status": "active",
			"pos_pin_hash": "$2a$hash", "password_hash": "$2a$pw", "token": "tok", "secret": "s3cret",
		}
	}
	for _, id := range []string{"e1", "e2", "e3", "e4"} {
		repo.Seed("Employee", row(id))
	}

	assertClean := func(where string, rows ...map[string]any) {
		t.Helper()
		if len(rows) == 0 {
			t.Fatalf("%s returned no rows", where)
		}
		for _, r := range rows {
			for _, f := range entitypolicy.SecretFields {
				if _, ok := r[f]; ok {
					t.Errorf("%s returned secret field %s", where, f)
				}
			}
		}
	}

	got, err := svc.Get(ctx, "e1")
	if err != nil {
		t.Fatal(err)
	}
	assertClean("Get", got)

	list, _, err := svc.List(ctx, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertClean("List", list...)

	data, err := svc.ListData(ctx, map[string]any{}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertClean("ListData", data...)

	cursor, _, _, err := svc.ListWithCursor(ctx, map[string]any{}, 10, "")
	if err != nil {
		t.Fatal(err)
	}
	assertClean("ListWithCursor", cursor...)

	page, err := svc.QueryPage(ctx, plugincaps.QueryPageParams{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	assertClean("QueryPage", page.Items...)

	grouped, err := NewCRUDService(EntityConfig{EntityName: "Employee", Module: "test"},
		&groupedPageRepo{rows: []map[string]any{row("e1"), row("e2")}}, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{}).
		QueryPage(ctx, plugincaps.QueryPageParams{GroupBy: "status", IncludeGroupItems: true})
	if err != nil {
		t.Fatal(err)
	}
	assertClean("QueryPage items of a grouped page", grouped.Items...)
	assertClean("QueryPage groups", grouped.Groups["active"]...)

	search, err := svc.Search(ctx, "Pat", 10)
	if err != nil {
		t.Fatal(err)
	}
	assertClean("Search", search...)

	created, err := svc.Create(ctx, map[string]any{"id": "e9", "name": "New"})
	if err != nil {
		t.Fatal(err)
	}
	assertClean("Create", created)

	updated, err := svc.Update(ctx, "e1", map[string]any{"name": "Renamed"})
	if err != nil {
		t.Fatal(err)
	}
	assertClean("Update", updated)

	archived, err := svc.Archive(ctx, "e2")
	if err != nil {
		t.Fatal(err)
	}
	assertClean("Archive", archived)
	restored, err := svc.Restore(ctx, "e2")
	if err != nil {
		t.Fatal(err)
	}
	assertClean("Restore", restored)
	voided, err := svc.Void(ctx, "e3")
	if err != nil {
		t.Fatal(err)
	}
	assertClean("Void", voided)
	if err := svc.Delete(ctx, "e4"); err != nil {
		t.Fatal(err)
	}
	if len(outbox.events) != 6 {
		t.Fatalf("%d events for six writes", len(outbox.events))
	}
	for _, event := range outbox.events {
		assertClean("the event "+string(event.Type), event.Payload)
	}

	revisions, _, err := repo.List(ctx, "entity_revisions", map[string]any{"entity_id": "e1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(revisions) == 0 {
		t.Fatal("expected a revision for the update")
	}
	for _, rev := range revisions {
		for _, key := range []string{"previous_data", "new_data"} {
			var snap map[string]any
			if err := json.Unmarshal([]byte(rev[key].(string)), &snap); err != nil {
				t.Fatal(err)
			}
			assertClean("revision "+key, snap)
		}
	}

	stored, err := repo.Get(ctx, "Employee", "e1")
	if err != nil {
		t.Fatal(err)
	}
	if stored["pos_pin_hash"] != "$2a$hash" {
		t.Fatalf("the stored row keeps its secrets; only what the service hands out is stripped: %v", stored)
	}
}

// groupedPageRepo answers QueryEntityPage the way the Postgres repository
// answers a grouped page: the rows once flat and once more under their group.
type groupedPageRepo struct {
	stubCRUDRepo
	rows []map[string]any
}

func (r *groupedPageRepo) QueryEntityPage(context.Context, string, plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{
		Items:      r.rows,
		Groups:     map[string][]map[string]any{"active": r.rows},
		GroupOrder: []string{"active"},
		GroupBy:    "status",
	}, nil
}
