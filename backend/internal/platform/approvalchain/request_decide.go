package approvalchain

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Actor is who decides: the caller's user id and role (and the base role
// and id of a custom role), and the further roles they hold.
type Actor struct {
	UserID   string
	Role     string
	BaseRole string
	// RoleID is the custom role the caller acts in, if any.
	RoleID string
	Others []tenant.RoleGrant
	// SelfApproval lets a requester decide: the caller found that nobody
	// else can (CanSelfApprove). The decision is recorded as self-approved.
	SelfApproval bool
	// ApproveAgain lets someone who approved an earlier stage decide the
	// stage the request waits at now: the caller found that nobody else can
	// (CanApproveAgain). The decision is recorded as approved again.
	ApproveAgain bool
	// For is the absent approver the caller decides for, nil when they decide in
	// their own right. ApproveAgain is then about that approver.
	For *StandIn
}

// DecidingActor is the actor the caller of ctx decides the chain request row
// as, with the two exceptions the rules make when nobody else can decide: a
// requester deciding their own request (CanSelfApprove) and an approver of an
// earlier stage deciding a later one (CanApproveAgain). A caller who may not
// decide it in their own right decides it for an approver they stand in for,
// when that approver could. It reads the company's role assignments in ctx's
// transaction.
func DecidingActor(ctx context.Context, row map[string]any) (Actor, error) {
	actor := ActorOf(tenant.FromContext(ctx))
	alone, err := CanSelfApprove(ctx, row, actor)
	if err != nil {
		return Actor{}, err
	}
	actor.SelfApproval = alone
	again, err := CanApproveAgain(ctx, row, actor)
	if err != nil {
		return Actor{}, err
	}
	actor.ApproveAgain = again
	if !IsChainRequest(row) || Authorize(row, actor) == nil {
		return actor, nil
	}
	return asStandIn(ctx, row, actor)
}

// ActorOf is the actor the caller of ctx decides as.
func ActorOf(scope tenant.Scope) Actor {
	actor := Actor{UserID: scope.UserID, Role: scope.Role, BaseRole: scope.BaseRoleType, RoleID: scope.RoleID}
	if grants := scope.Grants(); len(grants) > 1 {
		actor.Others = grants[1:]
	}
	return actor
}

func (a Actor) grants() []tenant.RoleGrant {
	return append([]tenant.RoleGrant{{Role: a.Role, BaseRoleType: a.BaseRole, RoleID: a.RoleID}}, a.Others...)
}

func (a Actor) matches(approver Approver) bool {
	switch approver.Type {
	case ApproverUser:
		return a.UserID != "" && a.UserID == approver.UserID
	case ApproverRole:
		return a.roleFor(approver) != ""
	}
	return false
}

// roleFor is the actor's role that approver names, "" when none does.
func (a Actor) roleFor(approver Approver) string {
	for _, g := range a.grants() {
		if approver.decidedBy(g.Role, g.BaseRoleType, g.RoleID) {
			return g.Role
		}
	}
	return ""
}

// decidingRole is the role the decision is recorded under: the one that makes
// the actor an approver, else the strongest they hold.
func (a Actor) decidingRole(approvers []Approver) string {
	for _, approver := range approvers {
		if role := a.roleFor(approver); role != "" {
			return role
		}
	}
	return a.Role
}

// isAdmin reports whether the actor administers the company.
func (a Actor) isAdmin() bool {
	return slices.ContainsFunc(a.grants(), func(g tenant.RoleGrant) bool {
		return IsAdminRole(g.Role) || IsAdminRole(g.BaseRoleType)
	})
}

// isRequester reports whether the actor submitted the request or entered its record.
func (a Actor) isRequester(snap *Snapshot) bool {
	return a.UserID != "" && slices.Contains(snap.RequesterIDs, a.UserID)
}

// CanSelfApprove reports whether actor, a requester of the chain request
// row, may decide it anyway: they administer the company, are an approver of
// the stage it waits at, and nobody else is (OtherApproverExists). It reads
// the company's role assignments in ctx's transaction. A company that turned
// admin self-approval off (Settings > Workflow) never self-approves: the
// request waits for another approver or its escalation.
func CanSelfApprove(ctx context.Context, row map[string]any, actor Actor) (bool, error) {
	if !workflowsettings.Current(ctx).AllowAdminSelfApproval {
		return false, nil
	}
	snap := SnapshotOf(row)
	if snap == nil || !actor.isRequester(snap) || !actor.isAdmin() {
		return false, nil
	}
	index, err := currentStage(row, snap)
	if err != nil {
		return false, err
	}
	approvers := snap.approvers(index)
	if !slices.ContainsFunc(approvers, actor.matches) {
		return false, nil
	}
	tokens := make([]string, 0, len(approvers))
	for _, approver := range approvers {
		tokens = append(tokens, approver.Token())
	}
	// Who already approved this stage cannot approve it again, so they are
	// nobody else who could decide it.
	exclude := slices.Clone(snap.RequesterIDs)
	for _, entry := range History(row) {
		if conv.ToInt(entry[HistoryStageKey]) == index+1 {
			exclude = appendDeciders(exclude, entry)
		}
	}
	others, err := OtherApproverExists(ctx, tokens, exclude)
	return !others, err
}

// ApprovedAgainKey marks a decision history entry made by someone who had
// already approved an earlier stage, because nobody else could decide.
const ApprovedAgainKey = "approved_again"

// CanApproveAgain reports whether actor, who approved an earlier stage of the
// chain request row, may decide the stage it waits at now. Stages are meant
// for different people, so normally they may not. But a request must never
// wait for nobody: when actor is an approver of the current stage and no
// other user can decide it (a chain whose last stage names the owner, who
// already approved the managers' stage as their superior; a company with one
// administrator), actor decides it. Requesters and the people who already
// approved do not count as "someone else". The same person never counts
// twice within one stage. It reads the company's role assignments in ctx's
// transaction.
func CanApproveAgain(ctx context.Context, row map[string]any, actor Actor) (bool, error) {
	snap := SnapshotOf(row)
	if snap == nil || actor.UserID == "" {
		return false, nil
	}
	index, err := currentStage(row, snap)
	if err != nil {
		return false, err
	}
	approvers := snap.approvers(index)
	if !slices.ContainsFunc(approvers, actor.matches) {
		return false, nil
	}
	approvedBefore := false
	exclude := slices.Clone(snap.RequesterIDs)
	for _, entry := range History(row) {
		if decidedBy(entry, actor.UserID) {
			if conv.ToInt(entry[HistoryStageKey]) == index+1 {
				return false, nil
			}
			approvedBefore = true
		}
		exclude = appendDeciders(exclude, entry)
	}
	if !approvedBefore {
		return false, nil
	}
	tokens := make([]string, 0, len(approvers))
	for _, approver := range approvers {
		tokens = append(tokens, approver.Token())
	}
	others, err := OtherApproverExists(ctx, tokens, exclude)
	return !others, err
}

// appendDeciders adds to ids who made a decision and whom they made it for.
func appendDeciders(ids []string, entry map[string]any) []string {
	for _, key := range []string{HistoryUserKey, HistoryOnBehalfKey} {
		if id := conv.AsString(entry[key]); id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Authorize checks that actor may decide the request now: it is pending, the
// actor neither submitted it nor entered its record (unless nobody else can
// decide: SelfApproval), has not approved the stage it waits at, has not
// approved an earlier stage (unless nobody else can decide: ApproveAgain),
// and is an approver of the stage it waits at. An actor standing in for an
// absent approver is held to authorizeStandIn.
func Authorize(row map[string]any, actor Actor) error {
	snap := SnapshotOf(row)
	if snap == nil {
		return fmt.Errorf("approval request %s was not routed by a chain", conv.AsString(row["id"]))
	}
	if status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))); status != StatusPending {
		return apperr.Conflict("This approval request is already " + status + ".")
	}
	index, err := currentStage(row, snap)
	if err != nil {
		return err
	}
	if actor.For != nil {
		return authorizeStandIn(row, snap, actor)
	}
	if actor.isRequester(snap) && !actor.SelfApproval {
		return apperr.Forbidden("You cannot decide a request for a record you entered or submitted. Another approver must review it.")
	}
	for _, entry := range History(row) {
		if !decidedBy(entry, actor.UserID) {
			continue
		}
		if conv.ToInt(entry[HistoryStageKey]) == index+1 {
			if conv.AsString(entry[HistoryUserKey]) != actor.UserID {
				return apperr.Forbidden("Your stand-in already approved this stage for you. It needs another approver.")
			}
			return apperr.Forbidden("You already approved this stage. It needs another approver.")
		}
		if !actor.ApproveAgain {
			return apperr.Forbidden("You already approved this request. Another approver must decide this stage.")
		}
	}
	for _, approver := range snap.approvers(index) {
		if actor.matches(approver) {
			return nil
		}
	}
	return apperr.Forbidden(fmt.Sprintf("This request is waiting for stage %d (%s). You are not one of its approvers.", index+1, snap.Stages[index].Name))
}

// Step is what one decision does to a chain request.
type Step struct {
	// Stage is the 1-based number of the stage the decision was made at.
	Stage int
	// Status is the request's status afterwards: still pending while stages
	// remain, else approved or rejected.
	Status string
	// Patch holds the columns the decision changes besides status: the
	// history, and when the request moves to the next stage its level,
	// approvers and snapshot.
	Patch map[string]any
}

// Closes reports whether the decision closed the request.
func (s Step) Closes() bool { return s.Status != StatusPending }

// Decide applies actor's decision (approved or rejected, with an optional
// reason) to a chain request. A rejection closes the request. An approval
// counts toward the stage; once the stage has its approvals the request moves
// to the next stage, or is approved after the last one. A company
// administrator may also cancel a pending request (StatusCancelled): nobody
// will decide it, and its record is sent back (ApplyOutcome).
func Decide(row map[string]any, actor Actor, decision, reason string, now time.Time) (Step, error) {
	switch decision {
	case StatusApproved, StatusRejected:
		if err := Authorize(row, actor); err != nil {
			return Step{}, err
		}
	case StatusCancelled:
		if !actor.isAdmin() {
			return Step{}, apperr.Forbidden("A chain request is approved or rejected by its approvers. Cancel the record to withdraw it, or ask a company administrator to cancel the request.")
		}
		if status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))); status != StatusPending {
			return Step{}, apperr.Conflict("This approval request is already " + status + ".")
		}
	default:
		return Step{}, apperr.Forbidden("A chain request is approved or rejected by its approvers. Cancel the record to withdraw it.")
	}
	snap := SnapshotOf(row)
	if snap == nil {
		return Step{}, fmt.Errorf("approval request %s was not routed by a chain", conv.AsString(row["id"]))
	}
	index, err := currentStage(row, snap)
	if err != nil {
		return Step{}, err
	}
	number := index + 1
	// authority is whose right to decide it is: the approver stood in for, whose
	// absence does not matter to an administrator's cancellation.
	authority := actor
	if actor.For != nil && decision != StatusCancelled {
		authority = actor.For.approver()
	}
	entry := map[string]any{
		HistoryDecisionKey: decision,
		HistoryUserKey:     actor.UserID,
		HistoryRoleKey:     authority.decidingRole(snap.approvers(index)),
		HistoryAtKey:       now.UTC().Format(time.RFC3339),
		HistoryStageKey:    number,
	}
	if authority.UserID != actor.UserID {
		entry[HistoryOnBehalfKey] = authority.UserID
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		entry[HistoryReasonKey] = reason
	}
	if actor.SelfApproval && actor.isRequester(snap) && decision != StatusCancelled {
		entry[SelfApprovedKey] = true
	}
	if actor.ApproveAgain && decision != StatusCancelled && approvedEarlier(History(row), authority.UserID) {
		entry[ApprovedAgainKey] = true
	}
	history := append(History(row), entry)
	encodedHistory, err := json.Marshal(history)
	if err != nil {
		return Step{}, fmt.Errorf("encode approval history: %w", err)
	}
	step := Step{Stage: number, Status: StatusPending, Patch: map[string]any{HistoryField: json.RawMessage(encodedHistory)}}
	switch {
	case decision == StatusCancelled:
		step.Status = StatusCancelled
	case decision == StatusRejected:
		step.Status = StatusRejected
	case stageApprovals(history, number) < snap.Stages[index].RequiredApprovals:
		// The stage waits for more approvers.
	case number == len(snap.Stages):
		step.Status = StatusApproved
	default:
		snap.enterStage(index+1, now)
		encoded, err := snap.encode()
		if err != nil {
			return Step{}, err
		}
		step.Patch[stageField] = number + 1
		step.Patch[approversKey] = snap.approverTokens(index + 1)
		step.Patch[SnapshotField] = encoded
	}
	return step, nil
}

// approvedEarlier reports whether userID has a decision in history.
func approvedEarlier(history []map[string]any, userID string) bool {
	return slices.ContainsFunc(history, func(entry map[string]any) bool { return decidedBy(entry, userID) })
}
