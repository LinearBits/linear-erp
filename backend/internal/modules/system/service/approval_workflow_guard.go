package service

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const approvalWorkflowEntity = "ApprovalWorkflow"

// isPendingApproval reports whether a request still waits for a decision:
// every request is created pending and leaves it once, when it is decided.
func isPendingApproval(status string) bool {
	return strings.ToLower(strings.TrimSpace(status)) == approvalchain.StatusPending
}

var approvalDecided = map[string]struct{}{
	route.ApprovalApproved: {}, route.ApprovalRejected: {}, route.ApprovalCancelled: {},
}

// approvalReasonField carries the approver's reason in the update that closes
// a request. It is not a column: the reason is recorded in the decision history.
const approvalReasonField = "reason"

// approvalSubmissionFields are written when a request is submitted and never
// after: which record it is about and who may decide it. The right to decide
// is read from them (the entity store's approver rule), and a decision signals
// the request's process run, so a client's update must not rewrite them.
// The chain a request was routed by (and where it stands in it) is the
// server's too.
var approvalSubmissionFields = []string{"entity_type", "entity_id", "required_approvers", approvalStageField, approvalchain.SnapshotField}

// approvalStageField is the 1-based stage a chain request waits at.
const approvalStageField = "current_level"

// approvalWorkflowService is the entity service of approval requests.
type approvalWorkflowService struct {
	*crud.CompositeService
	tx db.TxManager
}

// CanSelfApproveField is set on a pending request the caller submitted when
// they may decide it anyway, because nobody else can.
const CanSelfApproveField = "can_self_approve"

// DecidesForField names, on a pending request the caller decides only because
// they stand in for an absent approver, that approver.
const DecidesForField = "decides_for"

// List returns the requests, each pending one marked with whether the caller may
// decide it although they submitted it (CanSelfApproveField), or for whom they
// would (DecidesForField).
func (s *approvalWorkflowService) List(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := s.CompositeService.List(ctx, filters, limit, offset)
	if err != nil {
		return rows, total, err
	}
	stripApprovalSecrets(rows...)
	return rows, total, s.markDecidable(ctx, rows...)
}

// ListData is List without the count.
func (s *approvalWorkflowService) ListData(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	rows, err := s.CompositeService.ListData(ctx, filters, limit, offset)
	if err != nil {
		return rows, err
	}
	stripApprovalSecrets(rows...)
	return rows, s.markDecidable(ctx, rows...)
}

// ListWithCursor is List a page at a time, by id.
func (s *approvalWorkflowService) ListWithCursor(ctx context.Context, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	rows, total, remaining, err := s.CompositeService.ListWithCursor(ctx, filters, limit, cursor)
	if err != nil {
		return rows, total, remaining, err
	}
	stripApprovalSecrets(rows...)
	return rows, total, remaining, s.markDecidable(ctx, rows...)
}

// Search returns the requests found, marked like List's.
func (s *approvalWorkflowService) Search(ctx context.Context, query string, limit int) ([]map[string]any, error) {
	rows, err := s.CompositeService.Search(ctx, query, limit)
	if err != nil {
		return rows, err
	}
	stripApprovalSecrets(rows...)
	return rows, s.markDecidable(ctx, rows...)
}

// SearchPage is Search a page at a time.
func (s *approvalWorkflowService) SearchPage(ctx context.Context, query string, limit, offset int) ([]map[string]any, int64, error) {
	rows, total, err := s.CompositeService.SearchPage(ctx, query, limit, offset)
	if err != nil {
		return rows, total, err
	}
	stripApprovalSecrets(rows...)
	return rows, total, s.markDecidable(ctx, rows...)
}

// QueryPage is the sorted, searched or grouped list, which the inbox reads.
func (s *approvalWorkflowService) QueryPage(ctx context.Context, params plugincaps.QueryPageParams) (plugincaps.QueryPageResult, error) {
	page, err := s.CompositeService.QueryPage(ctx, params)
	if err != nil {
		return page, err
	}
	rows := slices.Clone(page.Items)
	for _, group := range page.Groups {
		rows = append(rows, group...)
	}
	stripApprovalSecrets(rows...)
	return page, s.markDecidable(ctx, rows...)
}

// Get returns the request, marked like List's.
func (s *approvalWorkflowService) Get(ctx context.Context, id string) (map[string]any, error) {
	row, err := s.CompositeService.Get(ctx, id)
	if err != nil || row == nil {
		return row, err
	}
	stripApprovalSecrets(row)
	return row, s.markDecidable(ctx, row)
}

// markDecidable sets CanSelfApproveField on the pending rows the caller
// submitted while administering the company and nobody else can decide, and
// DecidesForField on the ones they decide for an absent approver.
func (s *approvalWorkflowService) markDecidable(ctx context.Context, rows ...map[string]any) error {
	scope := tenant.FromContext(ctx)
	if s.tx == nil || scope.UserID == "" {
		return nil
	}
	pending := slices.DeleteFunc(slices.Clone(rows), func(row map[string]any) bool { return !isPendingApproval(conv.AsString(row["status"])) })
	if len(pending) == 0 {
		return nil
	}
	return s.tx.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		ctx = approvalchain.RememberStandIns(ctx)
		if scope.HasRole(approvalchain.IsAdminRole) {
			if err := markSelfApprovable(ctx, scope, pending); err != nil {
				return err
			}
		}
		for _, row := range pending {
			if row[CanSelfApproveField] == true {
				continue
			}
			approver, err := decidesFor(ctx, scope, row)
			if err != nil {
				return err
			}
			if approver != "" {
				row[DecidesForField] = approver
			}
		}
		return nil
	})
}

func markSelfApprovable(ctx context.Context, scope tenant.Scope, pending []map[string]any) error {
	actor := approvalchain.ActorOf(scope)
	for _, row := range pending {
		var alone bool
		var err error
		switch {
		case approvalchain.IsChainRequest(row):
			alone, err = approvalchain.CanSelfApprove(ctx, row, actor)
		case route.IsRequester(row, scope.UserID):
			alone, err = route.CanSelfApprove(ctx, row)
		}
		if err != nil {
			return err
		}
		if alone {
			row[CanSelfApproveField] = true
		}
	}
	return nil
}

// decidesFor is the absent approver the caller would decide the pending request
// row for, "" when they decide it in their own right or not at all.
func decidesFor(ctx context.Context, scope tenant.Scope, row map[string]any) (string, error) {
	standsIn, err := approvalchain.StandsIn(ctx)
	if err != nil || !standsIn {
		return "", err
	}
	if approvalchain.IsChainRequest(row) {
		actor, err := approvalchain.DecidingActor(ctx, row)
		if err != nil || actor.For == nil {
			return "", err
		}
		return actor.For.ForUserID, nil
	}
	if route.DecidesByRole(row, scope) {
		return "", nil
	}
	standIn, err := route.StandInFor(ctx, row)
	if err != nil || standIn == nil {
		return "", err
	}
	return standIn.ForUserID, nil
}

var _ crud.Service = (*approvalWorkflowService)(nil)

// Update returns the request as the whole update left it. Closing a request
// that a process run waits for records what became of the run after the
// status change (approvalRequests.afterUpdate), and a decision on a chain
// request moves its stage, so the row the status change returned is outdated
// by then.
func (s *approvalWorkflowService) Update(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	updated, err := s.CompositeService.Update(ctx, id, data)
	if err != nil || (route.ApprovalProcessOf(updated) == nil && !approvalchain.IsChainRequest(updated)) {
		return updated, err
	}
	return s.Get(ctx, id)
}

func newApprovalWorkflowService(deps pluginkit.ServiceDeps) *approvalWorkflowService {
	requests := approvalRequests{repo: deps.CRUD, now: deps.Now}
	cfg := crud.EntityConfigFor(approvalWorkflowEntity, "system")
	cfg.Validators = crud.RequireFields("entity_type", "entity_id")
	// A request is opened by submitting its record: the module that owns the
	// record routes it (approval chain or rule) and writes the request through
	// the repository. A request written through the entity API would name its
	// own approvers for any record, and their approval would move that record
	// past the company's routing.
	cfg.NormalizeCreate = func(context.Context, map[string]any) error {
		return apperr.Forbidden("an approval request is opened by submitting its record for approval")
	}
	cfg.NormalizeUpdate = requests.normalizeUpdate
	cfg.AfterUpdate = requests.afterUpdate
	cfg.BeforeDelete = requests.beforeDelete
	svc := &approvalWorkflowService{CompositeService: crud.NewCompositeServiceFromDeps(cfg, deps), tx: deps.TxMgr}
	// approval.requested, approval.decided and approval.escalated go out
	// through this service's outbox, wherever the request moved.
	approvalchain.SetPublisher(func(ctx context.Context, eventType events.Type, id string, payload map[string]any) error {
		return svc.PublishEventTx(ctx, eventType, tenant.FromContext(ctx).TenantID, tenant.FromContext(ctx).CompanyID, id, payload)
	})
	// The ERP monitors job rejects requests that waited past the company's
	// limit through this service, so the record moves as on any rejection.
	approvalchain.SetExpirer(func(ctx context.Context, id, reason string) error {
		_, err := svc.Update(approvalchain.WithSystemExpiry(ctx), id, map[string]any{
			"status": route.ApprovalRejected, approvalReasonField: reason,
		})
		return err
	})
	return svc
}

// approvalRequests holds the rules of an approval request that the generic
// entity service does not know: a request is decided once, the server records
// who decided it, when and why, and the process run that waited for the
// decision learns of it in the transaction that records it.
type approvalRequests struct {
	repo plugincaps.CRUDPort
	now  func(context.Context) time.Time
}

// normalizeUpdate checks a status change against the request's stored status
// and, when the change closes the request, appends the decision to its
// history. A status that only repeats the stored one is dropped from the
// patch, so afterUpdate sees a status exactly when the request moved. What the
// server wrote at submission, the decision history and the process link are
// not the client's to write: they are dropped from the patch.
func (a approvalRequests) normalizeUpdate(ctx context.Context, id string, data map[string]any) error {
	reason := strings.TrimSpace(conv.AsString(data[approvalReasonField]))
	delete(data, approvalReasonField)
	delete(data, route.ApprovalHistoryField)
	for _, field := range approvalSubmissionFields {
		delete(data, field)
	}
	rawStatus, movesStatus := data["status"]
	_, writesPayload := data["raw_payload"]
	if !movesStatus && !writesPayload {
		return nil
	}
	if a.repo == nil {
		return apperr.Forbidden("an approval request can only be decided from pending")
	}
	row, err := a.lockedRequest(ctx, id)
	if err != nil {
		return err
	}
	current := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
	if writesPayload && tenant.FromContext(ctx).UserID != "" {
		if !isPendingApproval(current) {
			return apperr.Forbidden("an approval request in status " + current + " stays decided")
		}
		if err := rejectForbiddenApprovalPayloadWrite(row, data); err != nil {
			return err
		}
	}
	if !isPendingApproval(current) {
		if movesStatus && strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus))) == current {
			delete(data, "status")
			return nil
		}
		return apperr.Forbidden("an approval request in status " + current + " stays decided")
	}
	route.KeepApprovalProcessLink(row, data)
	keepApprovalFigures(ctx, row, data)
	if !movesStatus {
		return nil
	}
	next := strings.ToLower(strings.TrimSpace(conv.AsString(rawStatus)))
	data["status"] = next
	if next == current {
		delete(data, "status")
		return nil
	}
	if next == route.ApprovalRejected && reason == "" && tenant.FromContext(ctx).UserID != "" {
		return errRejectionReason
	}
	if approvalchain.IsChainRequest(row) {
		return a.decideChainStage(ctx, row, next, reason, data)
	}
	if _, decided := approvalDecided[next]; !decided {
		return apperr.Forbidden("an approval request cannot move to " + next)
	}
	if utf8.RuneCountInString(reason) > entityplugin.MaxRejectionReasonRunes {
		return apperr.Validation(fmt.Sprintf("reason must be at most %d characters", entityplugin.MaxRejectionReasonRunes))
	}
	scope := tenant.FromContext(ctx)
	if next == route.ApprovalCancelled && !mayCancelApproval(row, scope) {
		return apperr.Forbidden("only the requester or a company administrator can cancel this request")
	}
	if approvalchain.IsSystemExpiry(ctx) {
		// The request waited past the company's time limit (Settings >
		// Workflow): the system rejects it, in its own name.
		if next != route.ApprovalRejected {
			return apperr.Forbidden("an expired approval request can only be rejected")
		}
		history, err := route.ApprovalHistoryWith(row, route.ApprovalDecision{
			Status: next, Reason: reason, DecidedByRole: approvalchain.SystemDecider,
		}, a.now(ctx))
		if err != nil {
			return err
		}
		data[route.ApprovalHistoryField] = history
		return nil
	}
	selfApproved := false
	if next != route.ApprovalCancelled && route.IsRequester(row, scope.UserID) {
		// A requester decides only when nobody else can: a company with one
		// administrator still gets its payroll approved, and the decision
		// says so.
		alone, err := route.CanSelfApprove(ctx, row)
		if err != nil {
			return err
		}
		if !alone {
			return apperr.Forbidden("you submitted this request, so someone else must decide it")
		}
		selfApproved = true
	}
	decision := route.ApprovalDecision{
		Status: next, Reason: reason, DecidedBy: scope.UserID, DecidedByRole: decidingRole(row, scope), SelfApproved: selfApproved,
	}
	if next != route.ApprovalCancelled && !route.DecidesByRole(row, scope) {
		// Whoever may decide it neither way is refused by the row policy.
		standIn, err := route.StandInFor(ctx, row)
		if err != nil {
			return err
		}
		if standIn != nil {
			decision.OnBehalfOf, decision.DecidedByRole = standIn.ForUserID, standIn.RoleFor(route.RequiredApproverRoles(row))
		}
	}
	history, err := route.ApprovalHistoryWith(row, decision, a.now(ctx))
	if err != nil {
		return err
	}
	data[route.ApprovalHistoryField] = history
	return nil
}

// decidingRole is the caller's role a decision is recorded under: the one that
// makes them an approver of the request, else the strongest they hold.
func decidingRole(row map[string]any, scope tenant.Scope) string {
	required := route.RequiredApproverRoles(row)
	for _, g := range scope.Grants() {
		if slices.ContainsFunc(required, func(role string) bool {
			return approvalchain.RoleSatisfies(role, g.Role, g.BaseRoleType)
		}) {
			return g.Role
		}
	}
	return scope.Role
}

// approvalFigureKeys are the raw_payload entries the approver is shown beside
// the record: what is being approved and for how much.
var approvalFigureKeys = []string{"amount", "reference"}

// keepApprovalFigures makes a signed-in caller's raw_payload leave the amount
// and reference the server recorded at submission as they are: rewritten on a
// pending request, the approver would decide on figures the record never had.
func keepApprovalFigures(ctx context.Context, stored, patch map[string]any) {
	client, supplied := patch["raw_payload"].(map[string]any)
	if !supplied || tenant.FromContext(ctx).UserID == "" {
		return
	}
	current, _ := stored["raw_payload"].(map[string]any)
	if current == nil {
		if raw, ok := stored["raw_payload"].(string); ok && raw != "" {
			_ = json.Unmarshal([]byte(raw), &current)
		} else if raw, ok := stored["raw_payload"].([]byte); ok && len(raw) > 0 {
			_ = json.Unmarshal(raw, &current)
		} else if raw, ok := stored["raw_payload"].(json.RawMessage); ok && len(raw) > 0 {
			_ = json.Unmarshal(raw, &current)
		}
	}
	for _, key := range approvalFigureKeys {
		if value, held := current[key]; held {
			client[key] = value
		} else {
			delete(client, key)
		}
	}
}

// mayCancelApproval reports whether the caller may withdraw a pending rule
// request: its requester (who submitted it, who entered its record, or who
// created the request), a company administrator, or the server itself (a
// scope without a user: a module closing the request with its record).
func mayCancelApproval(row map[string]any, scope tenant.Scope) bool {
	if scope.UserID == "" {
		return true
	}
	if route.IsRequester(row, scope.UserID) || scope.HasRole(approvalchain.IsAdminRole) {
		return true
	}
	for _, key := range []string{"created_by_id", "created_by"} {
		if strings.TrimSpace(conv.AsString(row[key])) == scope.UserID {
			return true
		}
	}
	return false
}

// decideChainStage records a decision on a request routed by an approval
// chain: an approval counts toward the stage the request waits at and moves
// it to the next stage once the stage has its approvals, so the request stays
// pending until the last stage approves it; a rejection closes it. Only the
// stage's approvers decide, never the requester (unless nobody else can), and
// nobody twice.
func (a approvalRequests) decideChainStage(ctx context.Context, row map[string]any, next, reason string, data map[string]any) error {
	if utf8.RuneCountInString(reason) > entityplugin.MaxRejectionReasonRunes {
		return apperr.Validation(fmt.Sprintf("reason must be at most %d characters", entityplugin.MaxRejectionReasonRunes))
	}
	var step approvalchain.Step
	if approvalchain.IsSystemExpiry(ctx) {
		if next != approvalchain.StatusRejected {
			return apperr.Forbidden("an expired approval request can only be rejected")
		}
		expired, err := approvalchain.Expire(row, reason, a.now(ctx))
		if err != nil {
			return err
		}
		step = expired
	} else {
		actor, err := approvalchain.DecidingActor(ctx, row)
		if err != nil {
			return err
		}
		if step, err = approvalchain.Decide(row, actor, next, reason, a.now(ctx)); err != nil {
			return err
		}
	}
	maps.Copy(data, step.Patch)
	if step.Closes() {
		data["status"] = step.Status
	} else {
		delete(data, "status")
	}
	return nil
}

// lockedRequest reads the request under a row lock that lasts until the
// update's transaction ends. Of two decisions made at the same moment the
// second therefore reads what the first decided and is refused, whichever
// caller the update came through; the lock is also the one a cancellation of
// the request's record takes before it touches the run, so the two cannot
// wait on each other.
func (a approvalRequests) lockedRequest(ctx context.Context, id string) (map[string]any, error) {
	lock := map[string]any{"id": id, "__skip_total": true}
	if _, _, err := a.repo.ListForUpdate(ctx, approvalWorkflowEntity, lock, 1, 0); err != nil {
		return nil, fmt.Errorf("lock approval request: %w", err)
	}
	return a.repo.Get(ctx, approvalWorkflowEntity, id)
}

// afterUpdate delivers the decision that just closed the request to the
// process run waiting for it, records on the request what became of the run,
// and moves the request's record (approved, sent back with the reason, or
// sent back because the request was cancelled) when its module registered
// how. It runs in the transaction of the update: the run and the record move
// if and only if the decision commits, and a delivery or outcome that fails
// fails the decision instead of losing it.
func (a approvalRequests) afterUpdate(ctx context.Context, id string, data map[string]any) error {
	if _, closed := approvalDecided[conv.AsString(data["status"])]; !closed {
		return a.announceNextStage(ctx, id, data)
	}
	row, err := a.repo.Get(ctx, approvalWorkflowEntity, id)
	if err != nil {
		return err
	}
	if err := approvalchain.PublishDecided(ctx, row); err != nil {
		return err
	}
	return a.closeRecord(ctx, row, conv.AsString(data["status"]))
}

// closeRecord moves what waited for a request that was just closed with
// status: the process run of a rule request (answered, or cancelled with the
// request), and the record, through the outcome its module registered. A
// cancelled request sends its record back too (approvalchain.ApplyOutcome):
// nobody will decide it, so nothing may keep waiting for it.
func (a approvalRequests) closeRecord(ctx context.Context, row map[string]any, status string) error {
	if !approvalchain.IsChainRequest(row) {
		delivery, err := route.DeliverApprovalDecision(ctx, row, route.ClosingDecisionOf(row))
		if err != nil {
			return err
		}
		if delivery != nil {
			if _, err := a.repo.Update(ctx, approvalWorkflowEntity, conv.AsString(row["id"]), map[string]any{"raw_payload": delivery.RawPayload(row)}); err != nil {
				return fmt.Errorf("record process delivery on approval request: %w", err)
			}
		}
		if !approvalchain.HasOutcome(conv.AsString(row["entity_type"])) {
			return nil
		}
	}
	return approvalchain.ApplyOutcome(ctx, row, status)
}

// announceNextStage publishes approval.requested for a chain request a
// decision just moved to its next stage, so that stage's approvers are told it
// waits for them, as the first stage's were when it was submitted. Only a
// decision that moves the stage writes current_level (decideChainStage; a
// client's current_level is dropped first); one that leaves the stage
// waiting for more approvals announces nothing.
func (a approvalRequests) announceNextStage(ctx context.Context, id string, data map[string]any) error {
	if _, advanced := data[approvalStageField]; !advanced {
		return nil
	}
	row, err := a.repo.Get(ctx, approvalWorkflowEntity, id)
	if err != nil {
		return err
	}
	if !approvalchain.IsChainRequest(row) {
		return nil
	}
	return approvalchain.PublishRequested(ctx, row)
}

// beforeDelete closes what waits for a pending request about to be deleted
// as if the request were cancelled: the process run is cancelled and the
// record sent back (a workflow run parked at a "Request approval" step
// fails), because with the request gone nothing could ever answer them.
func (a approvalRequests) beforeDelete(ctx context.Context, id string) error {
	row, err := a.repo.Get(ctx, approvalWorkflowEntity, id)
	if err != nil {
		return err
	}
	if !isPendingApproval(conv.AsString(row["status"])) {
		return nil
	}
	// Deleting a pending request withdraws it, so it takes what cancelling it
	// takes: the requester or a company administrator.
	if !mayCancelApproval(row, tenant.FromContext(ctx)) {
		return apperr.Forbidden("only the requester or a company administrator can withdraw this request")
	}
	if !approvalchain.IsChainRequest(row) {
		_, err = route.DeliverApprovalDecision(ctx, row, route.ApprovalDecision{Status: route.ApprovalCancelled})
		if err != nil || !approvalchain.HasOutcome(conv.AsString(row["entity_type"])) {
			return err
		}
	}
	return approvalchain.ApplyOutcome(ctx, row, approvalchain.StatusCancelled)
}
