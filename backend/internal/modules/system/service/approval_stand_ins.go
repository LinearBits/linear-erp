package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	approvalStandInEntity = "ApprovalStandIn"
	// maxStandInDays bounds one absence: a longer one is a change of roles.
	maxStandInDays = 366
	// standInsListed bounds the past ones the list still shows.
	standInsListed = 50
)

// ApprovalStandIn is one approver's stand-in: from one day to another another
// person decides the requests that wait for them.
type ApprovalStandIn struct {
	ID          string   `json:"id"`
	ApproverID  string   `json:"approver_id"`
	Approver    string   `json:"approver_name"`
	StandInID   string   `json:"stand_in_id"`
	StandIn     string   `json:"stand_in_name"`
	StartsOn    string   `json:"starts_on"`
	EndsOn      string   `json:"ends_on"`
	RecordTypes []string `json:"record_types"`
	CreatedByID string   `json:"created_by_id"`
	// State is upcoming, active, over (its last day passed) or ended (handed
	// back before it).
	State string `json:"state"`
	// CanChange: legacy combined flag (equal to CanEnd). Prefer CanEdit/CanEnd.
	CanChange bool `json:"can_change"`
	// CanEdit: the caller may change who stands in, dates, or covered kinds.
	CanEdit bool `json:"can_edit"`
	// CanEnd: the caller may hand this stand-in back early.
	CanEnd bool `json:"can_end"`
}

const (
	standInUpcoming = "upcoming"
	standInActive   = "active"
	standInOver     = "over"
	standInEnded    = "ended"
)

// ApprovalPerson is somebody who may decide approval requests in the company.
type ApprovalPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// CanNameFor: the caller may name a stand-in for them.
	CanNameFor bool `json:"can_name_for"`
}

type ApprovalStandInList struct {
	// Today is the company's day.
	Today       string            `json:"today"`
	Items       []ApprovalStandIn `json:"items"`
	People      []ApprovalPerson  `json:"people"`
	RecordTypes []string          `json:"record_types"`
}

// SaveApprovalStandInRequest names a stand-in, or changes the one id names.
type SaveApprovalStandInRequest struct {
	ID string `json:"id"`
	// ApproverID is who will be away; empty is the caller.
	ApproverID  string   `json:"approver_id"`
	StandInID   string   `json:"stand_in_id"`
	StartsOn    string   `json:"starts_on"`
	EndsOn      string   `json:"ends_on"`
	RecordTypes []string `json:"record_types"`
}

type EndApprovalStandInRequest struct {
	ID string `json:"id"`
}

type approvalStandIns struct {
	deps  pluginkit.ServiceDeps
	authz plugincaps.AuthorizationPort
	notes *crud.CompositeService
	now   func(context.Context) time.Time
}

// RegisterApprovalStandInFunctions registers who decides for an approver while
// they are away. Only somebody who may decide approval requests in the company
// can stand in: they see the requests already, and standing in adds the right to
// decide the ones that wait for the approver, nothing else
// (approvalchain.StandIn).
func RegisterApprovalStandInFunctions(registry *functions.Registry, deps pluginkit.ServiceDeps, authz plugincaps.AuthorizationPort) {
	s := &approvalStandIns{deps: deps, authz: authz, notes: newNotificationService(deps), now: deps.Now}
	approve := functions.WithPermission("approvalworkflow", plugincaps.ActionApprove)
	functions.RegisterTyped(registry, "listApprovalStandIns", s.List, approve, functions.WithReadOnly())
	functions.RegisterTyped(registry, "saveApprovalStandIn", s.Save, approve, functions.WithoutRecord())
	functions.RegisterTyped(registry, "endApprovalStandIn", s.End, approve, functions.WithoutRecord())
}

func (s *approvalStandIns) List(ctx context.Context, _ struct{}) (*ApprovalStandInList, error) {
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return nil, err
	}
	if scope.CompanyID == "" {
		return nil, apperr.BadRequest("open a company first")
	}
	people, err := s.approvers(ctx)
	if err != nil {
		return nil, err
	}
	today, err := s.today(ctx)
	if err != nil {
		return nil, err
	}
	out := &ApprovalStandInList{Today: today, Items: []ApprovalStandIn{}, People: []ApprovalPerson{}, RecordTypes: approvalchain.StandInRecordTypes}
	for _, p := range people {
		out.People = append(out.People, ApprovalPerson{ID: p.id, Name: p.name, CanNameFor: mayNameFor(scope, p)})
	}
	rows, err := s.load(ctx, postgres.Querier(ctx, s.deps.DB), today, "", false)
	if err != nil {
		return nil, err
	}
	out.Items = append(out.Items, rows...)
	return out, nil
}

// standInPerson is somebody who may decide requests, with the roles they hold.
type standInPerson struct {
	id, name string
	roles    []string
}

// approvers are the people who may decide approval requests in the company.
func (s *approvalStandIns) approvers(ctx context.Context) ([]standInPerson, error) {
	scope := tenant.FromContext(ctx)
	holders, err := plugincaps.PermissionHolders(ctx, s.authz, plugincaps.AuthorizeRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Resource: "approvalworkflow", Action: plugincaps.ActionApprove,
	})
	if err != nil {
		return nil, fmt.Errorf("list who may decide approval requests: %w", err)
	}
	roles := map[string][]string{}
	ids := make([]string, 0, len(holders))
	for _, h := range holders {
		roles[h.UserID] = tenant.FromContext(h.Ctx).RoleNames()
		ids = append(ids, h.UserID)
	}
	rows, err := postgres.Querier(ctx, s.deps.DB).Query(ctx, `SELECT id::text, COALESCE(NULLIF(btrim(full_name), ''), 'Unnamed user')
		FROM workspace_members WHERE tenant_id = $1::uuid AND id::text = ANY($2) ORDER BY 2, 1`, scope.TenantID, ids)
	if err != nil {
		return nil, err
	}
	var out []standInPerson
	var id, name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		out = append(out, standInPerson{id: id, name: name, roles: roles[id]})
		return nil
	})
	return out, err
}

// mayNameFor reports whether the caller may name a stand-in for p: for
// themselves, or, administering the company, for somebody who ranks below them.
func mayNameFor(scope tenant.Scope, p standInPerson) bool {
	if p.id == scope.UserID {
		return true
	}
	if !scope.HasRole(approvalchain.IsAdminRole) {
		return false
	}
	return !slices.ContainsFunc(p.roles, func(role string) bool {
		return !slices.ContainsFunc(scope.RoleNames(), func(mine string) bool { return rolelevel.CanAssign(mine, role) })
	})
}

func (s *approvalStandIns) today(ctx context.Context) (string, error) {
	scope := tenant.FromContext(ctx)
	var zone string
	if err := postgres.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT COALESCE(timezone, '') FROM companies WHERE tenant_id = $1::uuid AND id = $2`,
		scope.TenantID, scope.CompanyID).Scan(&zone); err != nil {
		return "", err
	}
	return companyday.Date(s.now(ctx), companyday.LocationNamed(zone)).Format(time.DateOnly), nil
}

// load reads one stand-in, or those of the company: what is to come first, then
// the latest of the past. locked holds its row.
func (s *approvalStandIns) load(ctx context.Context, q db.DBTX, today, id string, locked bool) ([]ApprovalStandIn, error) {
	scope := tenant.FromContext(ctx)
	sql := `SELECT s.id, s.approver_id, COALESCE(NULLIF(btrim(a.full_name), ''), 'Unnamed user'),
			s.stand_in_id, COALESCE(NULLIF(btrim(b.full_name), ''), 'Unnamed user'),
			to_char(s.starts_on, 'YYYY-MM-DD'), to_char(s.ends_on, 'YYYY-MM-DD'), s.record_types, s.created_by_id, s.ended_at IS NOT NULL
		FROM approval_stand_ins s
		JOIN workspace_members a ON a.tenant_id = s.tenant_id AND a.id = s.approver_id
		JOIN workspace_members b ON b.tenant_id = s.tenant_id AND b.id = s.stand_in_id
		WHERE s.tenant_id = $1::uuid AND s.company_id = $2 AND ($3 = '' OR s.id = $3)
		ORDER BY (s.ended_at IS NULL AND s.ends_on >= $4::date) DESC, s.ends_on DESC, s.created_at DESC, s.id LIMIT ` + fmt.Sprint(standInsListed)
	if locked {
		sql += ` FOR UPDATE OF s`
	}
	rows, err := q.Query(ctx, sql, scope.TenantID, scope.CompanyID, id, today)
	if err != nil {
		return nil, err
	}
	var out []ApprovalStandIn
	var item ApprovalStandIn
	var ended bool
	_, err = pgx.ForEachRow(rows, []any{&item.ID, &item.ApproverID, &item.Approver, &item.StandInID, &item.StandIn,
		&item.StartsOn, &item.EndsOn, &item.RecordTypes, &item.CreatedByID, &ended}, func() error {
		row := item
		row.RecordTypes = slices.Clone(item.RecordTypes)
		row.State = standInState(row, ended, today)
		canEnd := (row.State == standInActive || row.State == standInUpcoming) &&
			(scope.HasRole(approvalchain.IsAdminRole) || slices.Contains([]string{row.ApproverID, row.StandInID, row.CreatedByID}, scope.UserID))
		row.CanEnd = canEnd
		row.CanChange = canEnd
		row.CanEdit = canEnd && !(row.StandInID == scope.UserID && row.ApproverID != scope.UserID)
		out = append(out, row)
		return nil
	})
	return out, err
}

func standInState(row ApprovalStandIn, ended bool, today string) string {
	switch {
	case ended:
		return standInEnded
	case row.EndsOn < today:
		return standInOver
	case row.StartsOn > today:
		return standInUpcoming
	}
	return standInActive
}

// change runs fn in one transaction, holding the company's lock on its
// stand-ins: two of them named at once must not give one approver two for a day.
func (s *approvalStandIns) change(ctx context.Context, fn func(ctx context.Context, q db.DBTX, today string) error) error {
	scope, err := requireWorkspaceTenant(ctx)
	if err != nil {
		return err
	}
	if scope.CompanyID == "" || scope.UserID == "" {
		return apperr.BadRequest("open a company first")
	}
	return db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		q := postgres.Querier(ctx, s.deps.DB)
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('approval_stand_ins:' || $1::text, 0))`, scope.CompanyID); err != nil {
			return err
		}
		today, err := s.today(ctx)
		if err != nil {
			return err
		}
		return fn(ctx, q, today)
	})
}

func (s *approvalStandIns) Save(ctx context.Context, req SaveApprovalStandInRequest) (*ApprovalStandIn, error) {
	var saved ApprovalStandIn
	err := s.change(ctx, func(ctx context.Context, q db.DBTX, today string) error {
		scope := tenant.FromContext(ctx)
		next := ApprovalStandIn{
			ID: strings.TrimSpace(req.ID), ApproverID: strings.TrimSpace(req.ApproverID), StandInID: strings.TrimSpace(req.StandInID),
			StartsOn: strings.TrimSpace(req.StartsOn), EndsOn: strings.TrimSpace(req.EndsOn), CreatedByID: scope.UserID,
		}
		if next.ApproverID == "" {
			next.ApproverID = scope.UserID
		}
		var before *ApprovalStandIn
		if next.ID != "" {
			row, err := s.one(ctx, q, today, next.ID)
			if err != nil {
				return err
			}
			if row.StandInID == scope.UserID && row.ApproverID != scope.UserID {
				return apperr.Forbidden("only " + row.Approver + " or an administrator can change when you stand in for them. You can hand it back.").
					WithDetails(map[string]any{"reason": "stand_in_edit_forbidden"})
			}
			if row.State != standInActive && row.State != standInUpcoming {
				return apperr.Conflict("this stand-in is over. Name a new one")
			}
			before, next.ApproverID, next.CreatedByID = row, row.ApproverID, row.CreatedByID
		}
		var err error
		if next.RecordTypes, err = standInRecordTypes(req.RecordTypes); err != nil {
			return err
		}
		if err := checkStandInDays(before, &next, today); err != nil {
			return err
		}
		if err := s.checkPeople(ctx, scope, &next); err != nil {
			return err
		}
		if err := s.checkOverlap(ctx, q, next); err != nil {
			return err
		}
		if before == nil {
			next.ID = uuid.NewString()
			_, err = q.Exec(ctx, `INSERT INTO approval_stand_ins
				(id, tenant_id, company_id, approver_id, stand_in_id, starts_on, ends_on, record_types, created_by_id)
				VALUES ($1, $2::uuid, $3, $4, $5, $6::date, $7::date, $8, $9)`,
				next.ID, scope.TenantID, scope.CompanyID, next.ApproverID, next.StandInID, next.StartsOn, next.EndsOn, next.RecordTypes, scope.UserID)
		} else {
			_, err = q.Exec(ctx, `UPDATE approval_stand_ins SET stand_in_id = $3, starts_on = $4::date, ends_on = $5::date, record_types = $6, updated_at = now()
				WHERE id = $1 AND tenant_id = $2::uuid`, next.ID, scope.TenantID, next.StandInID, next.StartsOn, next.EndsOn, next.RecordTypes)
		}
		if err != nil {
			return err
		}
		row, err := s.one(ctx, q, today, next.ID)
		if err != nil {
			return err
		}
		saved = *row
		action := "update"
		if before == nil {
			action = "create"
		}
		changes := audit.Diff(standInAudit(before), standInAudit(&saved))
		if len(changes) == 0 {
			return nil
		}
		if err := s.record(ctx, q, action, saved, changes); err != nil {
			return err
		}
		if before == nil {
			err = crud.PublishCreated(ctx, approvalStandInEntity, saved.ID, standInRecord(saved))
		} else {
			err = crud.PublishUpdated(ctx, approvalStandInEntity, saved.ID, standInRecord(*before), standInRecord(saved))
		}
		if err != nil {
			return err
		}
		return s.tell(ctx, saved)
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// one reads a stand-in the caller may change and holds its row.
func (s *approvalStandIns) one(ctx context.Context, q db.DBTX, today, id string) (*ApprovalStandIn, error) {
	rows, err := s.load(ctx, q, today, id, true)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("stand-in", id)
	}
	return &rows[0], nil
}

func standInRecordTypes(asked []string) ([]string, error) {
	out := []string{}
	for _, t := range asked {
		t = strings.TrimSpace(t)
		if !slices.Contains(approvalchain.StandInRecordTypes, t) {
			return nil, apperr.Validation("choose which requests the stand-in decides from the list")
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out, nil
}

// checkStandInDays checks the days asked for. What has begun keeps its first day
// and its person: decisions may have been made under it.
func checkStandInDays(before, next *ApprovalStandIn, today string) error {
	first, err := time.Parse(time.DateOnly, next.StartsOn)
	if err != nil {
		return apperr.Validation("choose the first day").WithDetails(map[string]any{"field": "starts_on"})
	}
	last, err := time.Parse(time.DateOnly, next.EndsOn)
	if err != nil {
		return apperr.Validation("choose the last day").WithDetails(map[string]any{"field": "ends_on"})
	}
	if before != nil && before.State == standInActive {
		if next.StartsOn != before.StartsOn || next.StandInID != before.StandInID {
			return apperr.Conflict("this stand-in has started. Hand it back and name a new one to change the person or the first day")
		}
	} else if next.StartsOn < today {
		return apperr.Validation("the first day cannot be in the past").WithDetails(map[string]any{"field": "starts_on"})
	}
	if next.EndsOn < today || last.Before(first) {
		return apperr.Validation("the last day must be today or later, and not before the first day").WithDetails(map[string]any{"field": "ends_on"})
	}
	if int(last.Sub(first).Hours()/24)+1 > maxStandInDays {
		return apperr.Validation("a stand-in can be named for up to a year").WithDetails(map[string]any{"field": "ends_on"})
	}
	return nil
}

func (s *approvalStandIns) checkPeople(ctx context.Context, scope tenant.Scope, next *ApprovalStandIn) error {
	if next.StandInID == "" {
		return apperr.Validation("choose who stands in").WithDetails(map[string]any{"field": "stand_in_id"})
	}
	if next.StandInID == next.ApproverID {
		return apperr.Validation("choose somebody else to stand in").WithDetails(map[string]any{"field": "stand_in_id"})
	}
	people, err := s.approvers(ctx)
	if err != nil {
		return err
	}
	find := func(id string) *standInPerson {
		if i := slices.IndexFunc(people, func(p standInPerson) bool { return p.id == id }); i >= 0 {
			return &people[i]
		}
		return nil
	}
	approver := find(next.ApproverID)
	if approver == nil {
		return apperr.Validation("this person cannot decide approval requests, so nobody needs to stand in for them").WithDetails(map[string]any{"field": "approver_id"})
	}
	if !mayNameFor(scope, *approver) {
		return apperr.Forbidden("you can name a stand-in for yourself, or as an administrator for somebody whose role is below yours")
	}
	if approver.id != scope.UserID && next.StandInID == scope.UserID {
		return apperr.Forbidden("you cannot make yourself somebody's stand-in. They, or another administrator, can")
	}
	if find(next.StandInID) == nil {
		return apperr.Validation("a stand-in must be somebody who may already decide approval requests in this company").WithDetails(map[string]any{"field": "stand_in_id"})
	}
	return nil
}

// checkOverlap refuses a second stand-in of one approver for the same requests
// and days: who decided would depend on who came first.
func (s *approvalStandIns) checkOverlap(ctx context.Context, q db.DBTX, next ApprovalStandIn) error {
	scope := tenant.FromContext(ctx)
	var name, from, to string
	err := q.QueryRow(ctx, `SELECT COALESCE(NULLIF(btrim(u.full_name), ''), 'Unnamed user'), to_char(s.starts_on, 'YYYY-MM-DD'), to_char(s.ends_on, 'YYYY-MM-DD')
		FROM approval_stand_ins s JOIN workspace_members u ON u.tenant_id = s.tenant_id AND u.id = s.stand_in_id
		WHERE s.tenant_id = $1::uuid AND s.company_id = $2 AND s.approver_id = $3 AND s.id <> $4 AND s.ended_at IS NULL
		  AND s.starts_on <= $6::date AND s.ends_on >= $5::date
		  AND (s.record_types = '{}' OR $7::text[] = '{}' OR s.record_types && $7::text[])
		LIMIT 1`, scope.TenantID, scope.CompanyID, next.ApproverID, next.ID, next.StartsOn, next.EndsOn, next.RecordTypes).Scan(&name, &from, &to)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return apperr.Conflict(fmt.Sprintf("%s already stands in from %s to %s. Hand that back or choose other days", name, dayInWords(from), dayInWords(to)))
}

func dayInWords(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.Format("2 January 2006")
}

// End hands a stand-in back before its last day. Handing back what is over
// already changes nothing.
func (s *approvalStandIns) End(ctx context.Context, req EndApprovalStandInRequest) (*ApprovalStandIn, error) {
	var ended ApprovalStandIn
	err := s.change(ctx, func(ctx context.Context, q db.DBTX, today string) error {
		scope := tenant.FromContext(ctx)
		row, err := s.one(ctx, q, today, strings.TrimSpace(req.ID))
		if err != nil {
			return err
		}
		ended = *row
		if row.State == standInEnded || row.State == standInOver {
			return nil
		}
		if !row.CanEnd {
			return apperr.Forbidden("only the approver, the person standing in or an administrator can hand this back").
				WithDetails(map[string]any{"reason": "stand_in_end_forbidden"})
		}
		if _, err := q.Exec(ctx, `UPDATE approval_stand_ins SET ended_at = now(), ended_by_id = $3, updated_at = now()
			WHERE id = $1 AND tenant_id = $2::uuid`, row.ID, scope.TenantID, scope.UserID); err != nil {
			return err
		}
		ended.State, ended.CanChange, ended.CanEdit, ended.CanEnd = standInEnded, false, false, false
		if err := s.record(ctx, q, "update", ended, audit.Diff(standInAudit(row), standInAudit(&ended))); err != nil {
			return err
		}
		if err := crud.PublishUpdated(ctx, approvalStandInEntity, ended.ID, standInRecord(*row), standInRecord(ended)); err != nil {
			return err
		}
		return s.tell(ctx, ended)
	})
	if err != nil {
		return nil, err
	}
	return &ended, nil
}

// standInRecord is a stand-in as its record events carry it; its status is
// upcoming, active or ended.
func standInRecord(row ApprovalStandIn) map[string]any {
	return map[string]any{
		"id": row.ID, "approver_id": row.ApproverID, "approver_name": row.Approver,
		"stand_in_id": row.StandInID, "stand_in_name": row.StandIn,
		"starts_on": row.StartsOn, "ends_on": row.EndsOn, "record_types": row.RecordTypes,
		"created_by_id": row.CreatedByID, "status": row.State,
	}
}

func standInAudit(row *ApprovalStandIn) map[string]any {
	if row == nil {
		return map[string]any{}
	}
	types := "all"
	if len(row.RecordTypes) > 0 {
		types = strings.Join(row.RecordTypes, ", ")
	}
	return map[string]any{
		"approver_id": row.ApproverID, "stand_in_id": row.StandInID, "starts_on": row.StartsOn, "ends_on": row.EndsOn,
		"record_types": types, "handed_back": row.State == standInEnded,
	}
}

func (s *approvalStandIns) record(ctx context.Context, q db.DBTX, action string, row ApprovalStandIn, changes []audit.ChangeSet) error {
	entry := audit.NewEntry(ctx, approvalStandInEntity, row.ID, action)
	entry.EntityName, entry.Changes = "Stand-in for approvals", changes
	return audit.Insert(ctx, q, entry)
}

// tell writes to the approver and to who stands in for them, except the caller.
func (s *approvalStandIns) tell(ctx context.Context, row ApprovalStandIn) error {
	caller := tenant.FromContext(ctx).UserID
	days := dayInWords(row.StartsOn) + " to " + dayInWords(row.EndsOn)
	if row.StartsOn == row.EndsOn {
		days = dayInWords(row.StartsOn)
	}
	messages := map[string]string{
		row.StandInID:  fmt.Sprintf("You decide the approval requests that wait for %s, %s.", row.Approver, days),
		row.ApproverID: fmt.Sprintf("%s decides the approval requests that wait for you, %s.", row.StandIn, days),
	}
	title := "Stand-in for approvals"
	if row.State == standInEnded {
		title = "Stand-in for approvals handed back"
		messages[row.StandInID] = fmt.Sprintf("You no longer decide the approval requests that wait for %s.", row.Approver)
		messages[row.ApproverID] = fmt.Sprintf("%s no longer decides the approval requests that wait for you.", row.StandIn)
	}
	for _, id := range []string{row.StandInID, row.ApproverID} {
		if id == caller {
			continue
		}
		if _, err := s.notes.Create(ctx, map[string]any{
			"auth_user_id": id, "type": "approval", "priority": "normal", "title": title, "message": messages[id],
			"entity_type": approvalStandInEntity, "entity_id": row.ID, "action_url": approvalsInboxURL + "?stand-in=" + row.ID,
		}); err != nil {
			return fmt.Errorf("tell %s who stands in: %w", id, err)
		}
	}
	return nil
}
