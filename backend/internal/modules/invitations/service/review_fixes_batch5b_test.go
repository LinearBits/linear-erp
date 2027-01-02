package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type spyDeleteRepo struct {
	*fakeRepo
	deletedIDs []string
}

func (r *spyDeleteRepo) Delete(_ context.Context, id, _ string) error {
	r.deletedIDs = append(r.deletedIDs, id)
	return nil
}

func TestDeleteInvitation_RejectsNonPendingStatus(t *testing.T) {
	users := &fakeUsers{companyTenant: map[string]string{"co-1": "tenant-b"}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-b", UserID: "admin", Role: "tenant_admin"})

	for _, status := range []string{"accepted", "revoked", "expired"} {
		repo := &spyDeleteRepo{fakeRepo: newFakeRepo()}
		inv := pendingInvitation("done@example.com")
		inv.Status = status
		repo.byToken["tok-"+status] = inv

		svc := NewService(repo, users, testutil.NoOpTxManager{}, nil, "app.example.com").
			WithInviterAuthorization(&inviterAuth{roles: map[string]string{"admin": "company_admin"}})
		err := svc.DeleteInvitation(ctx, inv.ID, "co-1")
		if !apperr.IsConflict(err) {
			t.Fatalf("status=%s: err=%v, want conflict (409)", status, err)
		}
		if len(repo.deletedIDs) != 0 {
			t.Fatalf("status=%s: repository Delete called despite non-pending status: %v", status, repo.deletedIDs)
		}
	}
}
