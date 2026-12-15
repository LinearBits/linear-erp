package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process/processtest"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// unrestricted is the authorization of a caller whose data scope and field
// permissions hide nothing, so the entity API's own rules decide.
type unrestricted struct{ authztest.DenyAll }

func (unrestricted) PassesDataScope(context.Context, string, map[string]any) bool { return true }

func (unrestricted) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}

func (unrestricted) StripReadRestrictedFields(_ context.Context, _ string, row map[string]any) map[string]any {
	return row
}

// approvalEntityAPI serves approval requests the way PUT|PATCH
// /entities/ApprovalWorkflow/{id} does: the entity-access layer, which takes
// the row lock through locks and applies the generic write policy, in front
// of the approval-request service.
func approvalEntityAPI(requests *approvalWorkflowService, locks plugincaps.CRUDPort) *entityaccess.Service {
	registry := crud.NewServiceRegistry()
	registry.Register(approvalWorkflowEntity, requests)
	resolver := entityaccess.NewResolver(registry, locks, nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{})
	return entityaccess.New(locks, testutil.NoOpTxManager{}, unrestricted{}, resolver)
}

// The contract of the decision call said the approver who loses a race gets
// the approval-request service's refusal ("an approval request in status …
// stays decided"). No client of the entity API ever receives that text: the
// entity-access layer checks the generic write policy against the locked row
// before the service runs, and the policy's refusal is the answer. Both it
// and "not a named approver" are 403, so a client that waited for the
// documented text reported a missing permission instead of "already decided".
// This pins what the API really answers; the contract now says the same.
func TestApprovalDecision_OverTheEntityAPI_TheLoserOfARaceGetsTheWritePolicyRefusal(t *testing.T) {
	runs := processtest.Register(t)
	repo := testutil.NewMockEntityRepository()
	runID := seedLinkedRequest(t, repo)
	ctx := approverCtx("t1", "c1")
	store := crud.NewCRUDPort(repo)
	landed := false
	// The other approver's rejection commits while this decision waits for the row lock.
	locks := contendedCRUD{CRUDPort: store, whileWaiting: func() {
		if landed {
			return
		}
		landed = true
		if _, err := store.Update(ctx, approvalWorkflowEntity, "apr-1", map[string]any{"status": "rejected"}); err != nil {
			t.Errorf("the other approver's rejection: %v", err)
		}
	}}
	api := approvalEntityAPI(approvalInboxOver(store), locks)

	_, err := api.Update(ctx, approvalWorkflowEntity, "apr-1", map[string]any{"status": "approved"})

	if !apperr.IsForbidden(err) {
		t.Fatalf("second decision: err=%v, want 403", err)
	}
	if got, want := apperr.ClientMessage(err), "status rejected cannot be changed by a direct update"; got != want {
		t.Fatalf("second decision was refused with %q, want the generic write policy's %q", got, want)
	}
	stored, getErr := repo.Get(ctx, approvalWorkflowEntity, "apr-1")
	if getErr != nil {
		t.Fatal(getErr)
	}
	if stored["status"] != "rejected" || len(route.ApprovalHistoryOf(stored)) != 0 {
		t.Fatalf("request = %v, want the first decision untouched", stored)
	}
	if runs.Answer(runID) != nil {
		t.Fatalf("the refused decision reached the run: %+v", runs.Answer(runID))
	}
}

// The same decision sent again (a double click, a retried request) is not a
// lost race: the entity API answers it with the request as it stands.
func TestApprovalDecision_OverTheEntityAPI_TheSameDecisionAgainChangesNothing(t *testing.T) {
	runs := processtest.Register(t)
	repo := testutil.NewMockEntityRepository()
	runID := seedLinkedRequest(t, repo)
	ctx := approverCtx("t1", "c1")
	store := crud.NewCRUDPort(repo)
	api := approvalEntityAPI(approvalInboxOver(store), store)

	decided, err := api.Update(ctx, approvalWorkflowEntity, "apr-1", map[string]any{"status": "approved"})
	if err != nil {
		t.Fatalf("decide request: %v", err)
	}
	if delivery := deliveryOf(decided); decided["status"] != "approved" || delivery["outcome"] != "resumed" {
		t.Fatalf("decided request = %v, want approved with its run resumed", decided)
	}
	answer := runs.Answer(runID)

	repeated, err := api.Update(ctx, approvalWorkflowEntity, "apr-1", map[string]any{"status": "approved", "reason": "again"})
	if err != nil {
		t.Fatalf("repeating the decision: %v", err)
	}
	if repeated["status"] != "approved" || !reflect.DeepEqual(route.ApprovalHistoryOf(repeated), route.ApprovalHistoryOf(decided)) {
		t.Fatalf("repeated decision returned %v, want the request as first decided", repeated)
	}
	if !reflect.DeepEqual(deliveryOf(repeated), deliveryOf(decided)) {
		t.Fatalf("a repeated decision replaced the delivery: %v", deliveryOf(repeated))
	}
	if got := runs.Answer(runID); !reflect.DeepEqual(got, answer) {
		t.Fatalf("the run was answered again: %+v", got)
	}
}
