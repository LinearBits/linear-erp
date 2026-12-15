package testutil

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestMockEntityRepository_CRUDSearch(t *testing.T) {
	ctx := context.Background()
	m := NewMockEntityRepository()
	m.Seed("Product", map[string]any{"id": "p1", "name": "Alpha"}, map[string]any{"id": "p2", "name": "Beta"})

	got, err := m.Get(ctx, "Product", "p1")
	if err != nil || got["name"] != "Alpha" {
		t.Fatalf("Get: %v %#v", err, got)
	}

	rows, total, err := m.List(ctx, "Product", nil, 10, 0)
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("List: total=%d rows=%d err=%v", total, len(rows), err)
	}

	drows, err := m.ListData(ctx, "Product", nil, 1, 1)
	if err != nil || len(drows) != 1 {
		t.Fatalf("ListData: %v %d", err, len(drows))
	}

	n, err := m.Count(ctx, "Product", nil)
	if err != nil || n != 2 {
		t.Fatalf("Count: %v %d", err, n)
	}

	created, err := m.Create(ctx, "Product", map[string]any{"id": "p3", "name": "Gamma"})
	if err != nil || created["id"] != "p3" {
		t.Fatalf("Create: %v", err)
	}

	upd, err := m.Update(ctx, "Product", "p3", map[string]any{"name": "Gamma2"})
	if err != nil || upd["name"] != "Gamma2" {
		t.Fatalf("Update: %v", err)
	}

	ok, err := m.Delete(ctx, "Product", "p3")
	if err != nil || !ok {
		t.Fatalf("Delete: ok=%v err=%v", ok, err)
	}

	sr, err := m.Search(ctx, "Product", "alp", nil, 10)
	if err != nil || len(sr) != 1 {
		t.Fatalf("Search: %v %d", err, len(sr))
	}

	sp, st, err := m.SearchPage(ctx, "Product", "et", nil, 10, 0)
	if err != nil || st < 1 || len(sp) < 1 {
		t.Fatalf("SearchPage: %v total=%d len=%d", err, st, len(sp))
	}

	sc, err := m.SearchCount(ctx, "Product", "et", nil)
	if err != nil || sc < 1 {
		t.Fatalf("SearchCount: %v %d", err, sc)
	}

	res, err := m.QueryEntityPage(ctx, "Product", plugincaps.QueryPageParams{Limit: 1, Offset: 0})
	if err != nil || len(res.Items) != 1 {
		t.Fatalf("QueryEntityPage: %v", err)
	}

	_, err = m.Archive(ctx, "Product", "p1", "r")
	if err != nil {
		t.Fatalf("Archive: %v", err)
	}
	_, err = m.Restore(ctx, "Product", "p1")
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	_, err = m.Void(ctx, "Product", "p1", "v")
	if err != nil {
		t.Fatalf("Void: %v", err)
	}
}

func TestMockEntityRepository_ListFilterFunc(t *testing.T) {
	ctx := context.Background()
	m := NewMockEntityRepository()
	m.ListFilterFunc = func(_ string, filters map[string]any, items []map[string]any) []map[string]any {
		want, _ := filters["k"].(string)
		var out []map[string]any
		for _, it := range items {
			if it["k"] == want {
				out = append(out, it)
			}
		}
		return out
	}
	m.Seed("E", map[string]any{"id": "1", "k": "a"}, map[string]any{"id": "2", "k": "b"})
	rows, total, err := m.List(ctx, "E", map[string]any{"k": "a"}, 10, 0)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("ListFilter: total=%d rows=%d", total, len(rows))
	}
}

func TestMockEntityRepository_ListReturnsSnapshot(t *testing.T) {
	ctx := context.Background()
	m := NewMockEntityRepository()
	m.Seed("Product", map[string]any{"id": "p1", "name": "before"})

	rows, _, err := m.List(ctx, "Product", nil, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(ctx, "Product", "p1", map[string]any{"name": "after"}); err != nil {
		t.Fatal(err)
	}
	if got := rows[0]["name"]; got != "before" {
		t.Fatalf("listed row changed after repository update: got %v, want before", got)
	}

	rows[0]["name"] = "caller mutation"
	stored, err := m.Get(ctx, "Product", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got := stored["name"]; got != "after" {
		t.Fatalf("caller mutation changed stored row: got %v, want after", got)
	}
}

func TestMockEntityRepository_ResolveRegisterHome(t *testing.T) {
	ctx := context.Background()
	m := NewMockEntityRepository()
	m.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t", "company_id": "c"})
	tid, cid, err := m.ResolveRegisterHome(ctx, "reg-1")
	if err != nil || tid != "t" || cid != "c" {
		t.Fatalf("ResolveRegisterHome: %v %q %q", err, tid, cid)
	}
}
