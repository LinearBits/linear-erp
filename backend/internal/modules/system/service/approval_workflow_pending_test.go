package service

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// pendingAuthz grants the listed resource:action pairs and hides the listed
// ids through the data scope.
type pendingAuthz struct {
	plugincaps.AuthorizationPort
	grants map[string]bool
	hidden []string
}

func (a pendingAuthz) CheckPermission(_ context.Context, resource, action string) error {
	if a.grants[resource+":"+action] {
		return nil
	}
	return apperr.Forbidden("insufficient permissions")
}

func (a pendingAuthz) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	if len(a.hidden) > 0 {
		filters["__hidden"] = a.hidden
	}
	return filters
}

type pendingTx struct{}

func (pendingTx) WithTx(ctx context.Context, fn db.TxFunc) error             { return fn(ctx, nil) }
func (pendingTx) WithSerializableTx(ctx context.Context, fn db.TxFunc) error { return fn(ctx, nil) }

// pendingStore serves rows by entity, keeping those whose id (or entity_id)
// the filters ask for and the data scope does not hide.
type pendingStore struct {
	rows  map[string][]map[string]any
	reads []string
}

func (s *pendingStore) ListData(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, error) {
	s.reads = append(s.reads, entity)
	key := "id"
	if entity == approvalchain.RequestEntity {
		key = "entity_id"
	}
	wanted, _ := filters[key].(map[string]any)["$in"].([]string)
	hidden, _ := filters["__hidden"].([]string)
	var out []map[string]any
	for _, row := range s.rows[entity] {
		id := conv.AsString(row[key])
		if slices.Contains(wanted, id) && !slices.Contains(hidden, id) {
			out = append(out, row)
		}
	}
	return out, nil
}

func chainRequest(id, recordID, role string, requesters ...string) map[string]any {
	return map[string]any{
		"id": id, "entity_type": approvalchain.RecordLeaveRequest, "entity_id": recordID,
		"status": approvalchain.StatusPending, "current_level": 1, "approvals": []any{},
		"chain": map[string]any{
			"id": "chain-1", "name": "Leave approval", "requester_ids": requesters,
			"stages": []any{map[string]any{
				"name": "Managers", "required_approvals": 1,
				"approver": map[string]any{"type": "role", "role": role},
			}},
		},
	}
}

func routedRequest(id, recordID, role string, requesters ...string) map[string]any {
	return map[string]any{
		"id": id, "entity_type": approvalchain.RecordLeaveRequest, "entity_id": recordID,
		"status": approvalchain.StatusPending, "required_approvers": []any{role},
		"raw_payload": map[string]any{"requester_ids": requesters},
	}
}

func pendingCtx(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "me", Role: role})
}

func leaveStore() *pendingStore {
	return &pendingStore{rows: map[string][]map[string]any{
		"LeaveRequest": {{"id": "decide"}, {"id": "mine"}, {"id": "other-stage"}, {"id": "free"}, {"id": "hidden"}, {"id": "routed"}, {"id": "routed-admin"}},
		approvalchain.RequestEntity: {
			chainRequest("ap-decide", "decide", "manager", "someone"),
			chainRequest("ap-mine", "mine", "manager", "me"),
			chainRequest("ap-other", "other-stage", "company_admin", "someone"),
			chainRequest("ap-hidden", "hidden", "manager", "someone"),
			routedRequest("ap-routed", "routed", "manager", "someone"),
			routedRequest("ap-routed-admin", "routed-admin", "company_admin", "someone"),
		},
	}}
}

var pendingRecordIDs = []string{"decide", "mine", "other-stage", "free", "hidden", " decide ", "routed", "routed-admin"}

func TestApprovalRecordEntitiesCoverEveryRecordType(t *testing.T) {
	for _, recordType := range approvalchain.RecordTypes {
		if approvalRecordEntities[recordType] == "" {
			t.Errorf("record type %s names no entity", recordType)
		}
	}
}

// Of a page of leave requests, those waiting for a request are named with it:
// whether the caller sent it and whether they decide it now (the chain stage
// it waits at, or a role a rule named). A request the data scope hides is not
// answered.
func TestPendingApprovalsAnswersTheRecordsWaiting(t *testing.T) {
	store := leaveStore()
	reader := pendingApprovalReader{
		authz: pendingAuthz{grants: map[string]bool{"LeaveRequest:view": true, "approvalworkflow:approve": true}, hidden: []string{"hidden"}},
		tx:    pendingTx{}, store: store,
	}
	got, err := reader.read(pendingCtx("manager"), pendingApprovalsRequest{RecordType: " Leave_Request ", RecordIDs: pendingRecordIDs})
	if err != nil {
		t.Fatal(err)
	}
	want := []pendingApproval{
		{RecordID: "decide", ApprovalID: "ap-decide", CanDecide: true},
		{RecordID: "mine", ApprovalID: "ap-mine", RequestedByMe: true},
		{RecordID: "other-stage", ApprovalID: "ap-other"},
		{RecordID: "routed", ApprovalID: "ap-routed", CanDecide: true},
		{RecordID: "routed-admin", ApprovalID: "ap-routed-admin"},
	}
	if !slices.Equal(got.Items, want) {
		t.Fatalf("items = %+v, want %+v", got.Items, want)
	}
}

// Without the right to decide approval requests nobody decides a stage.
func TestPendingApprovalsWithoutApproveRight(t *testing.T) {
	reader := pendingApprovalReader{
		authz: pendingAuthz{grants: map[string]bool{"LeaveRequest:view": true}},
		tx:    pendingTx{}, store: leaveStore(),
	}
	got, err := reader.read(pendingCtx("manager"), pendingApprovalsRequest{RecordType: approvalchain.RecordLeaveRequest, RecordIDs: []string{"decide"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].CanDecide {
		t.Fatalf("items = %+v, want the request without a decision right", got.Items)
	}
}

func statusIs(code int) func(error) bool {
	return func(err error) bool { return apperr.HTTPStatus(err) == code }
}

func TestPendingApprovalsRefusals(t *testing.T) {
	granted := pendingAuthz{grants: map[string]bool{"LeaveRequest:view": true}}
	tooMany := make([]string, pendingApprovalsMaxIDs+1)
	for i := range tooMany {
		tooMany[i] = "id-" + strconv.Itoa(i)
	}
	cases := []struct {
		name  string
		ctx   context.Context
		authz pendingAuthz
		req   pendingApprovalsRequest
		check func(error) bool
	}{
		{"no company", tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "me", Role: "manager"}), granted,
			pendingApprovalsRequest{RecordType: approvalchain.RecordLeaveRequest, RecordIDs: []string{"decide"}}, statusIs(401)},
		{"customer", pendingCtx("customer"), granted,
			pendingApprovalsRequest{RecordType: approvalchain.RecordLeaveRequest, RecordIDs: []string{"decide"}}, statusIs(401)},
		{"unknown record type", pendingCtx("manager"), granted,
			pendingApprovalsRequest{RecordType: "invoice", RecordIDs: []string{"decide"}}, apperr.IsBadRequest},
		{"too many records", pendingCtx("manager"), granted,
			pendingApprovalsRequest{RecordType: approvalchain.RecordLeaveRequest, RecordIDs: tooMany}, apperr.IsBadRequest},
		{"records the caller may not see", pendingCtx("manager"), pendingAuthz{},
			pendingApprovalsRequest{RecordType: approvalchain.RecordLeaveRequest, RecordIDs: []string{"decide"}}, apperr.IsForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := leaveStore()
			reader := pendingApprovalReader{authz: tc.authz, tx: pendingTx{}, store: store}
			got, err := reader.read(tc.ctx, tc.req)
			if err == nil || !tc.check(err) {
				t.Fatalf("err = %v", err)
			}
			if got.Items == nil || len(got.Items) != 0 || len(store.reads) != 0 {
				t.Fatalf("a refusal answers nothing and reads nothing: %+v, reads %v", got.Items, store.reads)
			}
		})
	}
}

func TestPendingApprovalsWithoutRecordsReadsNothing(t *testing.T) {
	store := leaveStore()
	reader := pendingApprovalReader{authz: pendingAuthz{grants: map[string]bool{"LeaveRequest:view": true}}, tx: pendingTx{}, store: store}
	got, err := reader.read(pendingCtx("manager"), pendingApprovalsRequest{RecordType: approvalchain.RecordLeaveRequest, RecordIDs: []string{" ", ""}})
	if err != nil || got.Items == nil || len(got.Items) != 0 || len(store.reads) != 0 {
		t.Fatalf("got %+v, %v, reads %v", got.Items, err, store.reads)
	}
}
