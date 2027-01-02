package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func matchesCommissionFilter(entity, key string, value, filter any) bool {
	if strings.HasPrefix(key, "__") || key == "include_archived" || (entity == "Role" && key == "tenant_id" && value == nil) {
		return true
	}
	if op, ok := filter.(map[string]any); ok {
		if ids, ok := op["$in"].([]string); ok {
			return slices.Contains(ids, fmt.Sprint(value))
		}
	}
	return fmt.Sprint(value) == fmt.Sprint(filter)
}

type roleReadCounter struct {
	plugincaps.CRUDPort
	gets, lists, requested int
}

func (p *roleReadCounter) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	p.gets++
	return p.CRUDPort.Get(ctx, entity, id)
}

func (p *roleReadCounter) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	p.lists++
	ids := filters["id"].(map[string]any)["$in"].([]string)
	p.requested += len(ids)
	if entity != "Role" || len(ids) > pagination.InternalScanBatch || len(ids) != int(limit) || offset != 0 {
		return nil, 0, fmt.Errorf("unexpected %s lookup for %d ids at %d/%d", entity, len(ids), offset, limit)
	}
	return p.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func TestResolveRuleRoleCodesBatchesDistinctRoles(t *testing.T) {
	f := newFakeCRUD()
	counter := &roleReadCounter{CRUDPort: f}
	svc := testService(f)
	svc.deps.CRUD = counter
	ctx := scopedCtx("sales")
	if err := svc.resolveRuleRoleCodes(ctx, []commissionRule{{}}); err != nil {
		t.Fatal(err)
	}
	const count = pagination.InternalScanBatch
	rules := make([]commissionRule, count)
	for i := range rules {
		id := fmt.Sprintf("r-%d", i)
		rules[i].RoleID = id
		f.rows["Role"] = append(f.rows["Role"], map[string]any{"id": id, "role_code": " " + id + " "})
	}
	if err := svc.resolveRuleRoleCodes(ctx, rules); err != nil {
		t.Fatal(err)
	}
	for _, rule := range rules {
		if rule.RoleCode != rule.RoleID {
			t.Fatalf("incorrect rule code %+v", rule)
		}
	}
	if counter.gets != 0 || counter.lists != 1 || counter.requested != count {
		t.Fatalf("%d gets, %d lists for %d role IDs", counter.gets, counter.lists, counter.requested)
	}
	rules = append(rules, rules[0], commissionRule{RoleID: "unknown", RoleCode: "stale"})
	if err := svc.resolveRuleRoleCodes(ctx, rules); err != nil {
		t.Fatal(err)
	}
	if rules[count].RoleCode != "r-0" || rules[count+1].RoleCode != "" || counter.lists != 3 || counter.requested != 2*count+1 {
		t.Fatal("incorrectly resolved repeated, missing or second-page role")
	}
}

func TestResolveRuleRoleCodesPropagatesLookupFailure(t *testing.T) {
	f := newFakeCRUD()
	f.listErr = errors.New("role read failed")
	rules := []commissionRule{{RoleID: "r1"}}
	if err := testService(f).resolveRuleRoleCodes(scopedCtx("sales"), rules); !errors.Is(err, f.listErr) {
		t.Fatalf("expected role lookup failure, got %v", err)
	}
}
