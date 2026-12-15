package features

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// fakeFlagRevisions keeps flag bundle revisions in memory.
type fakeFlagRevisions struct {
	source    coderevision.Revision
	submitted map[string]bool
	published []string
	pending   int
}

func (s *fakeFlagRevisions) SubmitForApproval(_ context.Context, _, resourceID string, content any, _ string) (*coderevision.Revision, error) {
	s.submitted = content.(map[string]bool)
	s.pending++
	return &coderevision.Revision{ID: "rev-new", ResourceID: resourceID, Status: coderevision.StatusPendingApproval}, nil
}

func (s *fakeFlagRevisions) PublishOwn(_ context.Context, id string) (*coderevision.Revision, error) {
	s.published = append(s.published, id)
	s.pending--
	return &coderevision.Revision{ID: id, Status: coderevision.StatusPublished}, nil
}

func (s *fakeFlagRevisions) Withdraw(_ context.Context, id, _ string) (*coderevision.Revision, error) {
	s.pending--
	return &coderevision.Revision{ID: id}, nil
}

func (s *fakeFlagRevisions) Approve(context.Context, string) (*coderevision.Revision, error) {
	return nil, nil
}

func (s *fakeFlagRevisions) Reject(context.Context, string, string) (*coderevision.Revision, error) {
	return nil, nil
}

func (s *fakeFlagRevisions) Get(_ context.Context, id string) (*coderevision.Revision, error) {
	rev := s.source
	rev.ID = id
	return &rev, nil
}

func (s *fakeFlagRevisions) List(context.Context, string, string, int) ([]coderevision.Revision, error) {
	return nil, nil
}

// oneCompanySettings is a tenant with one company and no flags saved yet.
type oneCompanySettings struct{ created map[string]any }

func (s *oneCompanySettings) List(_ context.Context, entity string, _ map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if entity == "Company" {
		return []map[string]any{{"id": "c1"}}, 1, nil
	}
	return nil, 0, nil
}

func (s *oneCompanySettings) ListForUpdate(ctx context.Context, entity string, f map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return s.List(ctx, entity, f, limit, offset)
}

func (s *oneCompanySettings) Create(_ context.Context, _ string, payload map[string]any) (map[string]any, error) {
	s.created = payload
	return payload, nil
}

func (s *oneCompanySettings) Update(context.Context, string, string, map[string]any) (map[string]any, error) {
	return nil, nil
}

// Restoring an earlier set puts its flags back at once, like a save by the same
// operator: it used to file a revision that waited for a second approver, which
// the operator who asked could not give, and every save after it was refused
// while it waited.
func TestRequestFlagBundleLiveRestore_AppliesTheEarlierSetAtOnce(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "operator", Role: "platform_admin"})
	revs := &fakeFlagRevisions{source: coderevision.Revision{
		ResourceType:   coderevision.ResourceFeatureFlagBundle,
		ResourceID:     "t1",
		RevisionNumber: 2,
		Status:         coderevision.StatusSuperseded,
		// A flag the app has dropped since is left out, not refused.
		Content: json.RawMessage(`{"pos_returns":false,"automation_engine":true}`),
	}}
	settings := &oneCompanySettings{}
	svc := &FlagBundleService{flags: NewService(settings), revs: revs}

	rev, err := svc.RequestFlagBundleLiveRestore(ctx, "rev-2", "")
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if rev.Status != coderevision.StatusPublished || revs.pending != 0 {
		t.Fatalf("restore left status %q with %d pending revisions, want it published with none pending", rev.Status, revs.pending)
	}
	if got := revs.submitted; len(got) != 1 || got["pos_returns"] != false {
		t.Fatalf("restored bundle = %v, want only pos_returns=false", got)
	}
	value, _ := settings.created["value"].(map[string]bool)
	if value == nil || value["pos_returns"] != false || settings.created["company_id"] != "c1" {
		t.Fatalf("company flags written = %v, want pos_returns off for c1", settings.created)
	}
}
