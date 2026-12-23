package approvalchain

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// HistoryOnBehalfKey names, in a decision history entry, the approver the
// decider stood in for.
const HistoryOnBehalfKey = "on_behalf_of"

// StandInRecordTypes are the kinds of request a stand-in can be limited to. One
// that names none covers all of them, and the questions of workflows too.
var StandInRecordTypes = RecordTypes

// StandIn is an approver who is away, seen from who decides for them: the
// person standing in decides what the approver could decide at that moment, by
// the roles the approver holds then, and nothing else changes for them.
type StandIn struct {
	ID string
	// ForUserID is the approver who is away.
	ForUserID string
	// RecordTypes limits it to some kinds of request; empty covers all.
	RecordTypes []string
	Grants      []tenant.RoleGrant
}

// Covers reports whether the stand-in is for requests about recordType. A
// till's request is decided on the spot by whoever runs the floor.
func (s StandIn) Covers(recordType string) bool {
	recordType = strings.TrimSpace(recordType)
	return recordType != POSApprovalEntity && (len(s.RecordTypes) == 0 || slices.Contains(s.RecordTypes, recordType))
}

func (s StandIn) approver() Actor {
	actor := Actor{UserID: s.ForUserID}
	if len(s.Grants) > 0 {
		actor.Role, actor.RoleID, actor.Others = s.Grants[0].Role, s.Grants[0].RoleID, s.Grants[1:]
	}
	return actor
}

// standInDaysQuery lists the stand-ins around today with the company's clock:
// which day it is there is settled in Go (InForce).
const standInDaysQuery = `
SELECT s.id, s.approver_id, s.stand_in_id, s.record_types, s.starts_on, s.ends_on, COALESCE(c.timezone, '')
FROM approval_stand_ins s
JOIN companies c ON c.tenant_id = s.tenant_id AND c.id = s.company_id
WHERE s.tenant_id = $1::uuid AND s.company_id = $2 AND s.ended_at IS NULL
  AND s.starts_on <= ($3::timestamptz AT TIME ZONE 'UTC')::date + 1
  AND s.ends_on >= ($3::timestamptz AT TIME ZONE 'UTC')::date - 1`

type standInDay struct {
	StandIn
	by string
}

// inForce lists the caller's company's stand-ins in force at now.
func inForce(ctx context.Context, q rowQuerier, now time.Time) ([]standInDay, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, nil
	}
	rows, err := q.Query(ctx, standInDaysQuery, scope.TenantID, scope.CompanyID, now)
	if err != nil {
		return nil, fmt.Errorf("look up stand-ins: %w", err)
	}
	defer rows.Close()
	var out []standInDay
	for rows.Next() {
		var s standInDay
		var from, to time.Time
		var zone string
		if err := rows.Scan(&s.ID, &s.ForUserID, &s.by, &s.RecordTypes, &from, &to, &zone); err != nil {
			return nil, fmt.Errorf("look up stand-ins: %w", err)
		}
		today := companyday.Date(now, companyday.LocationNamed(zone)).Format(time.DateOnly)
		if from.Format(time.DateOnly) <= today && today <= to.Format(time.DateOnly) {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// StandInsOf lists the approvers userID stands in for at now, each with the
// roles they hold in the caller's company. An approver who left it or was
// suspended has nothing to hand over.
func StandInsOf(ctx context.Context, q rowQuerier, userID string, now time.Time) ([]StandIn, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, nil
	}
	days, err := inForce(ctx, q, now)
	if err != nil {
		return nil, err
	}
	var out []StandIn
	var ids []string
	for _, day := range days {
		if day.by == userID {
			out = append(out, day.StandIn)
			ids = append(ids, day.ForUserID)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	scope := tenant.FromContext(ctx)
	rows, err := q.Query(ctx, approverAssignmentsQuery+`
  AND ur.auth_user_id::text = ANY($3)`, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, fmt.Errorf("look up the roles of absent approvers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, roleType, roleID string
		if err := rows.Scan(&id, &roleType, &roleID); err != nil {
			return nil, fmt.Errorf("look up the roles of absent approvers: %w", err)
		}
		for i := range out {
			if out[i].ForUserID == id {
				out[i].Grants = append(out[i].Grants, tenant.RoleGrant{Role: roleType, RoleID: roleID})
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("look up the roles of absent approvers: %w", err)
	}
	return slices.DeleteFunc(out, func(s StandIn) bool { return len(s.Grants) == 0 }), nil
}

// WithStandIns adds to approvers who stands in for them at now on requests about
// recordType. It leaves out the excluded users (the requesters) and whoever may
// not decide in the company any more.
func WithStandIns(ctx context.Context, q rowQuerier, approvers []string, recordType string, exclude []string, now time.Time) ([]string, error) {
	days, err := inForce(ctx, q, now)
	if err != nil {
		return nil, err
	}
	var standing []string
	for _, day := range days {
		if slices.Contains(approvers, day.ForUserID) && day.Covers(recordType) && !slices.Contains(exclude, day.by) {
			standing = append(standing, day.by)
		}
	}
	if standing, err = activeMembers(ctx, q, standing); err != nil {
		return nil, err
	}
	out := slices.Clone(approvers)
	for _, id := range standing {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// ---- reading them once per call ------------------------------------------------

type standInsKey struct{}

type rememberedStandIns struct {
	read bool
	list []StandIn
}

// RememberStandIns makes the checks under ctx read the caller's stand-ins once,
// for a page of requests.
func RememberStandIns(ctx context.Context) context.Context {
	return context.WithValue(ctx, standInsKey{}, &rememberedStandIns{})
}

// callerStandIns are the approvers the caller of ctx stands in for now, read in
// ctx's transaction. A decision is made in one; outside it a caller has only
// their own rights.
func callerStandIns(ctx context.Context) ([]StandIn, error) {
	held, _ := ctx.Value(standInsKey{}).(*rememberedStandIns)
	if held != nil && held.read {
		return held.list, nil
	}
	scope := tenant.FromContext(ctx)
	tx := db.TxFromContext(ctx)
	if tx == nil || scope.UserID == "" || scope.TillRegisterID != "" {
		return nil, nil
	}
	list, err := StandInsOf(ctx, tx, scope.UserID, time.Now())
	if err != nil {
		return nil, err
	}
	if held != nil {
		held.read, held.list = true, list
	}
	return list, nil
}

// StandsIn reports whether the caller of ctx stands in for anybody now.
func StandsIn(ctx context.Context) (bool, error) {
	list, err := callerStandIns(ctx)
	return len(list) > 0, err
}

// ---- deciding for an absent approver --------------------------------------------

// asStandIn is actor deciding the chain request row for an approver they stand
// in for, or actor as they are when none of those approvers could decide it.
func asStandIn(ctx context.Context, row map[string]any, actor Actor) (Actor, error) {
	list, err := callerStandIns(ctx)
	if err != nil {
		return actor, err
	}
	for i := range list {
		if !list[i].Covers(conv.AsString(row["entity_type"])) {
			continue
		}
		again, err := CanApproveAgain(ctx, row, list[i].approver())
		if err != nil {
			return actor, err
		}
		standing := actor
		standing.SelfApproval, standing.ApproveAgain, standing.For = false, again, &list[i]
		if Authorize(row, standing) == nil {
			return standing, nil
		}
	}
	return actor, nil
}

// authorizeStandIn checks a decision made for an absent approver: the approver
// could make it now, and the person standing in has nothing to do with the
// request themselves. They neither submitted it nor entered its record, whether
// or not anybody else can decide, and have not decided it before: one person
// must not give two of its approvals.
func authorizeStandIn(row map[string]any, snap *Snapshot, actor Actor) error {
	if actor.isRequester(snap) {
		return apperr.Forbidden("You cannot decide a request for a record you entered or submitted, not for somebody else either.")
	}
	for _, entry := range History(row) {
		if decidedBy(entry, actor.UserID) {
			return apperr.Forbidden("You already decided this request once. Another approver must decide this stage.")
		}
	}
	approver := actor.For.approver()
	approver.ApproveAgain = actor.ApproveAgain
	return Authorize(row, approver)
}

// decidedBy reports whether a decision history entry is userID's: their own, or
// made for them by who stood in.
func decidedBy(entry map[string]any, userID string) bool {
	return userID != "" && (conv.AsString(entry[HistoryUserKey]) == userID || conv.AsString(entry[HistoryOnBehalfKey]) == userID)
}

// RuleRequestersKey is the raw_payload key of a request no chain routed that
// lists who submitted it and who entered its record.
const RuleRequestersKey = "requester_ids"

// RuleRequesters reads RuleRequestersKey.
func RuleRequesters(row map[string]any) []string {
	var payload map[string]any
	if err := decodeJSON(row["raw_payload"], &payload); err != nil {
		return nil
	}
	ids, _ := payload[RuleRequestersKey].([]any)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if text, _ := id.(string); strings.TrimSpace(text) != "" {
			out = append(out, strings.TrimSpace(text))
		}
	}
	return out
}

// RoleStandIn is the approver the caller of ctx may decide row for, a request
// that no chain routed and that waits for one of the roles required (none: a
// workspace administrator). It is nil when there is none, and when the caller or
// that approver is one of the requesters.
func RoleStandIn(ctx context.Context, row map[string]any, required []string) (*StandIn, error) {
	requesterIDs := RuleRequesters(row)
	if slices.Contains(requesterIDs, tenant.FromContext(ctx).UserID) {
		return nil, nil
	}
	list, err := callerStandIns(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if !list[i].Covers(conv.AsString(row["entity_type"])) || slices.Contains(requesterIDs, list[i].ForUserID) {
			continue
		}
		if list[i].RoleFor(required) != "" {
			return &list[i], nil
		}
	}
	return nil, nil
}

// RoleFor is the approver's role that decides what one of the roles required
// decides, "" when none does.
func (s StandIn) RoleFor(required []string) string {
	for _, g := range s.Grants {
		if len(required) == 0 && (g.Role == "tenant_admin" || g.Role == "admin") {
			return g.Role
		}
		if slices.ContainsFunc(required, func(role string) bool { return RoleSatisfies(role, g.Role) }) {
			return g.Role
		}
	}
	return ""
}
