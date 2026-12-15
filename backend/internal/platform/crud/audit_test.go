package crud

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestRepoAuditWriter_Write(t *testing.T) {
	repo := &stubAuditRepo{called: make(chan struct{}, 1)}
	w := NewRepoAuditWriter(repo)
	ctx := context.Background()
	entry := audit.Entry{
		EntityType: "Product", EntityID: "p1", Action: "create",
		TenantID: "t1", CompanyID: "c1", UserID: "u1", RequestID: "req1",
		Timestamp: time.Now(),
	}
	w.WriteEntry(ctx, entry)
	select {
	case <-repo.called:
	case <-time.After(100 * time.Millisecond):
		t.Error("repo was not called")
	}
}

type stubAuditRepo struct {
	called chan struct{}
}

func (s *stubAuditRepo) List(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *stubAuditRepo) ListWithCursor(
	_ context.Context,
	_ string,
	_ map[string]any,
	_ int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	return nil, 0, 0, nil
}

func (s *stubAuditRepo) Get(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if entity == "AuditLog" {
		select {
		case s.called <- struct{}{}:
		default:
		}
	}
	return payload, nil
}

func (s *stubAuditRepo) Update(_ context.Context, _, _ string, _ map[string]any) (map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) Delete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (s *stubAuditRepo) HardDelete(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func (s *stubAuditRepo) Archive(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) Restore(_ context.Context, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) Void(_ context.Context, _, _, _ string) (map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) Search(_ context.Context, _ string, _ string, _ []string, _ int32) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) SearchPage(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *stubAuditRepo) SearchPageData(
	_ context.Context,
	_ string,
	_ string,
	_ []string,
	_, _ int32,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) SearchCount(_ context.Context, _ string, _ string, _ []string) (int64, error) {
	return 0, nil
}

func (s *stubAuditRepo) ListData(_ context.Context, _ string, _ map[string]any, _, _ int32) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) Count(_ context.Context, _ string, _ map[string]any) (int64, error) {
	return 0, nil
}

func (s *stubAuditRepo) ListForUpdate(
	_ context.Context,
	_ string,
	_ map[string]any,
	_, _ int32,
) ([]map[string]any, int64, error) {
	return nil, 0, nil
}

func (s *stubAuditRepo) QueryEntityPage(
	_ context.Context,
	_ string,
	_ plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (s *stubAuditRepo) QueryEntityData(_ context.Context, _ string, _ plugincaps.QueryPageParams, _ func(map[string]any) error) error {
	return nil
}

func (s *stubAuditRepo) CountEntity(_ context.Context, _ string, _ plugincaps.QueryPageParams) (int64, error) {
	return 0, nil
}

func (s *stubAuditRepo) QueryAnalytical(
	context.Context,
	string,
	plugincaps.Pagination,
	map[string]any,
	[]plugincaps.GroupOption,
	[]plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return nil, nil
}

func (s *stubAuditRepo) Sum(_ context.Context, _, _ string, _ map[string]any) (float64, error) {
	return 0, nil
}

func (s *stubAuditRepo) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (s *stubAuditRepo) ResolveRegisterHome(context.Context, string) (string, string, error) {
	return "", "", nil
}

var _ entitystore.EntityRepository = (*stubAuditRepo)(nil)
