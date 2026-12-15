package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type productNavigationRepository struct {
	plugincaps.CRUDPort
	counts []plugincaps.QueryPageParams
	page   plugincaps.QueryPageParams
}

func (r *productNavigationRepository) Get(context.Context, string, string) (map[string]any, error) {
	return map[string]any{
		"id": "older", "tenant_id": "tenant-1", "company_id": "company-1",
		"created_at": time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC),
	}, nil
}

func (r *productNavigationRepository) CountEntity(_ context.Context, _ string, params plugincaps.QueryPageParams) (int64, error) {
	r.counts = append(r.counts, params)
	if len(r.counts) == 1 {
		return 350, nil
	}
	return 1, nil
}

func (r *productNavigationRepository) QueryEntityPage(_ context.Context, _ string, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	r.page = params
	total := int64(600)
	return plugincaps.QueryPageResult{
		Total: &total,
		Items: []map[string]any{{"id": "previous"}, {"id": "older"}, {"id": "next"}},
	}, nil
}

type productNavigationAuth struct {
	plugincaps.AuthorizationPort
	visible bool
}

func (a productNavigationAuth) PassesDataScope(context.Context, string, map[string]any) bool {
	return a.visible
}

func (a productNavigationAuth) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	filters["id"] = map[string]any{"$in": []string{"previous", "older", "next"}}
	return filters
}

func TestProductNavigationPreservesScopeAcrossTheRankAndNeighborQueries(t *testing.T) {
	repo := &productNavigationRepository{}
	svc := &DefaultService{repo: repo, authz: productNavigationAuth{visible: true}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-1", Role: "company_admin",
	})

	got, err := svc.GetProductNavigation(ctx, types.ProductNavigationRequest{ProductID: "older"})
	want := types.ProductNavigationResponse{PreviousID: "previous", NextID: "next", Position: 352, Total: 600}
	if err != nil || got != want {
		t.Fatalf("navigation got %+v, %v, want %+v", got, err, want)
	}
	if len(repo.counts) != 2 || repo.page.Offset != 350 || repo.page.Limit != 3 || repo.page.Sort != "-created_at,id" {
		t.Fatalf("expected a three-row catalog window, got %+v", repo.page)
	}
	wantIDs := map[string]any{"$in": []string{"previous", "older", "next"}}
	for _, query := range append(repo.counts, repo.page) {
		if query.Filters["company_id"] != "company-1" || !reflect.DeepEqual(query.Filters["id"], wantIDs) {
			t.Fatalf("query dropped its row or company scope: %+v", query)
		}
	}
}

func TestProductNavigationDoesNotRankRecordsOutsideTheCallerScope(t *testing.T) {
	repo := &productNavigationRepository{}
	svc := &DefaultService{repo: repo, authz: productNavigationAuth{}}

	_, err := svc.GetProductNavigation(context.Background(), types.ProductNavigationRequest{ProductID: "older"})
	if !apperr.IsNotFound(err) || len(repo.counts) != 0 || repo.page.Limit != 0 {
		t.Fatalf("hidden product triggered navigation: %v, %+v, %+v", err, repo.counts, repo.page)
	}
}
