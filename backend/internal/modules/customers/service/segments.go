package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	segmentEntity   = "CustomerSegment"
	segmentResource = "customersegment"

	segmentEvery      = 24 * time.Hour
	segmentRetry      = 2 * time.Hour
	dueSegments       = 500
	maxSegmentMembers = 100
	// maxBuyers is more customers than one company keeps.
	maxBuyers = 5_000_000
)

// firstDay is before anything a customer bought.
var firstDay = time.Date(1970, 1, 2, 0, 0, 0, 0, time.UTC)

// Segments works out who is in a segment and what they buy.
type Segments struct {
	deps    pluginkit.ServiceDeps
	records *entityaccess.Service
	store   *repository.PostgresRepository
	tx      dbpkg.TxManager
	authz   plugincaps.AuthorizationPort
	audit   audit.Writer
	// actions asks the company's rules on what the hour does by itself.
	actions *functions.Registry
}

// NewSegments returns the segments service.
func NewSegments(deps pluginkit.ServiceDeps, store *repository.PostgresRepository) *Segments {
	return &Segments{
		deps: deps, records: entityaccess.FromDeps(deps), store: store, tx: deps.TxMgr,
		authz: pluginkit.AuthorizationFromRegistry(deps.Registry), audit: deps.Audit, actions: functions.NewRegistry(),
	}
}

// RegisterSegmentFunctions registers what a segment's page does.
func RegisterSegmentFunctions(registry *functions.Registry, s *Segments) {
	s.actions = registry
	functions.RegisterTyped(registry, "setSegmentRules", s.SetRules,
		functions.WithPermission(segmentResource, plugincaps.ActionEdit), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "previewSegmentRules", s.Preview,
		functions.WithPermission(segmentResource, plugincaps.ActionEdit), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "refreshSegment", s.Refresh,
		functions.WithPermission(segmentResource, plugincaps.ActionEdit), functions.WithWholeCompany(),
		functions.WithLifecycle(functions.Lifecycle{Entity: segmentEntity, Verb: "refresh", IDKey: "segment_id"}))
	functions.RegisterTyped(registry, "listSegmentMembers", s.Members,
		functions.WithPermission(segmentResource, plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	functions.RegisterTyped(registry, "listSegmentChoices", s.Choices,
		functions.WithPermission(segmentResource, plugincaps.ActionEdit), functions.WithReadOnly(), functions.WithWholeCompany())
}

type segmentFigures struct {
	Customers int64   `json:"customers"`
	AvgSpent  float64 `json:"avg_spent"`
	AvgOrders float64 `json:"avg_orders"`
}

func figuresOf(f repository.AudienceFigures) segmentFigures {
	return segmentFigures{Customers: f.Customers, AvgSpent: f.AvgSpent, AvgOrders: f.AvgOrders}
}

type previewSegmentRequest struct {
	Match string        `json:"match"`
	Rules []SegmentRule `json:"rules"`
}

type segmentRulesRequest struct {
	SegmentID string        `json:"segment_id"`
	Match     string        `json:"match"`
	Rules     []SegmentRule `json:"rules"`
}

type segmentRequest struct {
	SegmentID string `json:"segment_id"`
}

// company refuses a role that sees part of the company's customers: a segment
// counts them all.
func (s *Segments) company(ctx context.Context) error {
	if plugincaps.SeesPartOfCompany(ctx, s.authz, "customer") {
		return apperr.Forbidden("Segments count the customers of the whole company, and your role covers part of it.")
	}
	return nil
}

// asked checks rules somebody wrote: against the company's own fields and
// groups, and against what the caller's role may see of a customer.
func (s *Segments) asked(ctx context.Context, match string, rules []SegmentRule) (string, []SegmentRule, customfields.Fields, error) {
	if match = strings.TrimSpace(match); match == "" {
		match = matchAll
	}
	if match != matchAll && match != matchAny {
		return "", nil, nil, apperr.Validation("choose whether all rules or any of them must hold").WithDetails(map[string]any{"field": "match"})
	}
	own, err := s.ownFields(ctx)
	if err != nil {
		return "", nil, nil, err
	}
	if rules, err = normalRules(rules, own); err != nil {
		return "", nil, nil, err
	}
	for i, r := range rules {
		fields := segmentColumns[r.Field]
		if fields == nil && !r.readsPurchases() {
			fields = []string{r.Field}
		}
		if !s.shows(ctx, fields...) {
			return "", nil, nil, apperr.Forbidden("Your role does not show the detail this rule asks about.").
				WithDetails(map[string]any{"field": fmt.Sprintf("rules.%d", i), "rule": i})
		}
		if r.Field == "group" {
			missing, err := s.store.GroupsMissing(ctx, r.Value.([]string))
			if err != nil {
				return "", nil, nil, err
			}
			if len(missing) > 0 {
				return "", nil, nil, ruleError(i, "one of the customer groups no longer exists")
			}
		}
	}
	return match, rules, own, nil
}

func (s *Segments) shows(ctx context.Context, fields ...string) bool {
	row := make(map[string]any, len(fields))
	for _, f := range fields {
		row[f] = "x"
	}
	return len(s.authz.StripReadRestrictedFields(ctx, customerEntity, row)) == len(fields)
}

func (s *Segments) ownFields(ctx context.Context) (customfields.Fields, error) {
	return customfields.Load(ctx, dbpkg.Querier(ctx, s.deps.DB), customerEntity)
}

// audience is who keeps to the rules today, on the company's calendar.
func (s *Segments) audience(ctx context.Context, match string, rules []SegmentRule, own customfields.Fields) (repository.Audience, error) {
	scope := tenant.FromContext(ctx)
	loc := companyday.Location(ctx, s.deps.CRUD, scope.CompanyID)
	now := s.deps.Now(ctx)
	today := companyday.Date(now, loc)
	return audienceOf(ctx, rules, match, own, today.Format(time.DateOnly), func(ctx context.Context, days int) ([]repository.Bought, error) {
		window := plugincaps.SalesWindow{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, TZ: loc.String(),
			Start: firstDay, End: companyday.End(today, loc),
		}
		if days > 0 {
			window.Start = time.Date(today.Year(), today.Month(), today.Day()-days+1, 0, 0, 0, 0, loc)
		}
		return s.bought(ctx, window)
	})
}

// Spent is what one customer bought until today, less what they brought back.
func (s *Segments) Spent(ctx context.Context, customerID string) (float64, error) {
	scope := tenant.FromContext(ctx)
	loc := companyday.Location(ctx, s.deps.CRUD, scope.CompanyID)
	rows, err := s.bought(ctx, plugincaps.SalesWindow{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, TZ: loc.String(),
		Start: firstDay, End: companyday.End(companyday.Date(s.deps.Now(ctx), loc), loc),
		Scope: plugincaps.RowScope{"customer_id": customerID},
	})
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		if row.CustomerID == customerID {
			return row.Spent, nil
		}
	}
	return 0, nil
}

// bought adds what the tills and orders sold to what was only invoiced. A
// module that is off sold nothing.
func (s *Segments) bought(ctx context.Context, w plugincaps.SalesWindow) ([]repository.Bought, error) {
	var parts [][]plugincaps.CustomerPurchases
	sales, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.SalesReportingCapability)
	if err != nil {
		return nil, fmt.Errorf("resolve sales reporting: %w", err)
	}
	if on {
		rows, err := sales.PurchasesByCustomer(ctx, w, maxBuyers)
		if err != nil {
			return nil, err
		}
		parts = append(parts, rows)
	}
	finance, on, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.FinanceDocumentsCapability)
	if err != nil {
		return nil, fmt.Errorf("resolve finance documents: %w", err)
	}
	if on {
		rows, err := finance.InvoicedByCustomer(ctx, w)
		if err != nil {
			return nil, err
		}
		parts = append(parts, rows)
	}
	place := map[string]int{}
	var out []repository.Bought
	for _, rows := range parts {
		for _, row := range rows {
			i, seen := place[row.CustomerID]
			if !seen {
				i = len(out)
				place[row.CustomerID] = i
				out = append(out, repository.Bought{CustomerID: row.CustomerID})
			}
			out[i].Orders += row.Orders
			out[i].Spent += row.Spent
			if row.Last.After(out[i].Last) {
				out[i].Last = row.Last
			}
		}
	}
	return out, nil
}

// Preview says how many customers keep to the rules, without keeping them.
func (s *Segments) Preview(ctx context.Context, req previewSegmentRequest) (segmentFigures, error) {
	if err := s.company(ctx); err != nil {
		return segmentFigures{}, err
	}
	match, rules, own, err := s.asked(ctx, req.Match, req.Rules)
	if err != nil || len(rules) == 0 {
		return segmentFigures{}, err
	}
	a, err := s.audience(ctx, match, rules, own)
	if err != nil {
		return segmentFigures{}, err
	}
	f, err := s.store.CountAudience(ctx, a)
	return figuresOf(f), err
}

// may opens the segment for the caller to change.
func (s *Segments) may(ctx context.Context, id string) (string, error) {
	if err := s.company(ctx); err != nil {
		return "", err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", apperr.Validation("segment_id is required")
	}
	row, err := s.records.Open(ctx, segmentEntity, id)
	if err != nil {
		return "", err
	}
	if !s.records.InScopeFor(ctx, segmentEntity, row, plugincaps.ActionEdit) {
		return "", apperr.Forbidden("record outside data scope")
	}
	return id, nil
}

// SetRules says who belongs in the segment and works out who does.
func (s *Segments) SetRules(ctx context.Context, req segmentRulesRequest) (segmentFigures, error) {
	id, err := s.may(ctx, req.SegmentID)
	if err != nil {
		return segmentFigures{}, err
	}
	match, rules, _, err := s.asked(ctx, req.Match, req.Rules)
	if err != nil {
		return segmentFigures{}, err
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return segmentFigures{}, err
	}
	set := repository.SegmentRules{ID: id, Match: match, Rules: raw}
	var before repository.SegmentRules
	var out segmentFigures
	err = dbpkg.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		var err error
		if before, err = s.hold(ctx, id); err != nil {
			return err
		}
		kept, err := s.store.SetSegmentRules(ctx, set, len(rules) == 0)
		if err != nil {
			return err
		}
		if len(rules) == 0 {
			return announceSegment(ctx, before.Row, kept)
		}
		out, err = s.fill(ctx, set, before.Row)
		return err
	})
	if err != nil {
		return segmentFigures{}, err
	}
	s.audit.Write(ctx, segmentEntity, id, "rules_changed", map[string]any{
		"before": map[string]any{"match": before.Match, "rules": json.RawMessage(before.Rules)},
		"match":  match, "rules": json.RawMessage(raw), "customers": out.Customers,
	})
	return out, nil
}

// Refresh works out the segment now.
func (s *Segments) Refresh(ctx context.Context, req segmentRequest) (segmentFigures, error) {
	id, err := s.may(ctx, req.SegmentID)
	if err != nil {
		return segmentFigures{}, err
	}
	return s.refresh(ctx, id)
}

func (s *Segments) refresh(ctx context.Context, id string) (segmentFigures, error) {
	var out segmentFigures
	err := dbpkg.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		var err error
		out, err = s.workOut(ctx, id)
		return err
	})
	if err == nil {
		return out, nil
	}
	return segmentFigures{}, s.notRefreshed(ctx, id, err)
}

// notRefreshed says on the segment why its members were not worked out, and
// when they are tried again. It returns that reason.
func (s *Segments) notRefreshed(ctx context.Context, id string, err error) error {
	problem, next := "The members could not be worked out. It is tried again shortly.", s.deps.Now(ctx).Add(segmentRetry)
	if apperr.IsClientStatus(err) {
		problem, next = apperr.ClientMessage(err), s.deps.Now(ctx).Add(segmentEvery)
	}
	if noteErr := s.note(ctx, id, problem, next); noteErr != nil {
		err = errors.Join(err, noteErr)
	}
	return err
}

func (s *Segments) note(ctx context.Context, id, problem string, next time.Time) error {
	return dbpkg.WithReadCommittedTx(ctx, s.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		return s.store.NoteSegmentProblem(ctx, id, problem, next)
	})
}

func (s *Segments) hold(ctx context.Context, id string) (repository.SegmentRules, error) {
	segment, err := s.store.HoldSegment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return segment, apperr.NotFound("segment", id)
	}
	return segment, err
}

// workOut makes the customers who keep to the stored rules the members. The
// segment is held, so two at once follow each other.
func (s *Segments) workOut(ctx context.Context, id string) (segmentFigures, error) {
	segment, err := s.hold(ctx, id)
	if err != nil {
		return segmentFigures{}, err
	}
	return s.fill(ctx, segment, segment.Row)
}

// fill works out a segment that is held. before is its record as it was, which
// the announcement compares with.
func (s *Segments) fill(ctx context.Context, segment repository.SegmentRules, before map[string]any) (segmentFigures, error) {
	rules, err := decodeRules(segment.Rules)
	if err != nil || len(rules) == 0 {
		return segmentFigures{}, err
	}
	own, err := s.ownFields(ctx)
	if err != nil {
		return segmentFigures{}, err
	}
	a, err := s.audience(ctx, segment.Match, rules, own)
	if err != nil {
		return segmentFigures{}, err
	}
	kept, err := s.store.KeepAudience(ctx, segment.ID, a, s.deps.Now(ctx).Add(segmentEvery))
	if err != nil {
		return segmentFigures{}, err
	}
	return figuresOf(kept.AudienceFigures), announceSegment(ctx, before, kept)
}

// announceSegment tells the company's workflows what became of a segment, with
// the customers who entered and left it. A night in which nothing changed is no
// news.
func announceSegment(ctx context.Context, before map[string]any, kept repository.KeptAudience) error {
	changed := kept.Entered > 0 || kept.Left > 0
	for _, field := range []string{"rules", "rules_match", "customer_count", "avg_ltv", "avg_order_frequency", "refresh_problem"} {
		changed = changed || !reflect.DeepEqual(before[field], kept.Row[field])
	}
	if !changed {
		return nil
	}
	return crud.PublishUpdated(ctx, segmentEntity, conv.AsString(kept.Row["id"]), before, merged(kept.Row, map[string]any{
		"entered_count": kept.Entered, "entered_customer_ids": kept.EnteredIDs,
		"left_count": kept.Left, "left_customer_ids": kept.LeftIDs,
	}))
}

// RefreshDue works out every segment that is due, each in its own company. One
// that cannot be says so on itself and holds nobody else up.
func (s *Segments) RefreshDue(ctx context.Context) error {
	due, err := repository.DueSegments(tenant.BypassContext(ctx), s.deps.DB, s.deps.Now(ctx), dueSegments)
	if err != nil {
		return fmt.Errorf("find the segments that are due: %w", err)
	}
	for _, d := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: d.TenantID, CompanyID: d.CompanyID, UserID: "system", Role: "system"})
		if !s.deps.IsPluginEnabled(scoped, d.TenantID, "customers") {
			if err := s.note(scoped, d.ID, "", s.deps.Now(ctx).Add(segmentEvery)); err != nil {
				return err
			}
			continue
		}
		if err = s.actions.Ask(scoped, "refreshSegment", segmentRequest{SegmentID: d.ID}); err != nil {
			err = s.notRefreshed(scoped, d.ID, err)
		} else {
			_, err = s.refresh(scoped, d.ID)
		}
		if err != nil && !apperr.IsClientStatus(err) {
			logging.LogInfraFailure(scoped, "customers.segment_refresh_failed", "customers.Segments.RefreshDue", "refresh", err)
		}
	}
	return nil
}

// SegmentsOf implements plugincaps.CustomerSegmentsPort.
func (s *Segments) SegmentsOf(ctx context.Context, customerID string) ([]string, error) {
	return s.store.SegmentsOf(ctx, customerID)
}

type segmentMembersRequest struct {
	SegmentID string `json:"segment_id"`
	Limit     int    `json:"limit"`
	Offset    int    `json:"offset"`
}

type segmentMember struct {
	Customer       map[string]any `json:"customer"`
	Orders         int64          `json:"orders"`
	Spent          float64        `json:"spent"`
	LastPurchaseOn string         `json:"last_purchase_on,omitempty"`
}

type segmentMembersResponse struct {
	Members []segmentMember `json:"members"`
	Total   int64           `json:"total"`
}

// Members lists who is in the segment, the biggest spenders first.
func (s *Segments) Members(ctx context.Context, req segmentMembersRequest) (segmentMembersResponse, error) {
	out := segmentMembersResponse{Members: []segmentMember{}}
	if err := s.company(ctx); err != nil {
		return out, err
	}
	if err := entityaccess.CheckPermission(ctx, s.authz, customerEntity, plugincaps.ActionView); err != nil {
		return out, err
	}
	if req.Limit == 0 {
		req.Limit = 25
	}
	if req.Limit < 1 || req.Limit > maxSegmentMembers || req.Offset < 0 {
		return out, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxSegmentMembers)).WithDetails(map[string]any{"field": "limit"})
	}
	if _, err := s.records.Open(ctx, segmentEntity, strings.TrimSpace(req.SegmentID)); err != nil {
		return out, err
	}
	members, total, err := s.store.SegmentMembers(ctx, strings.TrimSpace(req.SegmentID), req.Limit, req.Offset)
	if err != nil {
		return out, err
	}
	out.Total = total
	for _, m := range members {
		row, err := s.records.Open(ctx, customerEntity, m.CustomerID)
		if apperr.IsNotFound(err) {
			continue
		}
		if err != nil {
			return out, err
		}
		member := segmentMember{Customer: card(s.records.Readable(ctx, customerEntity, row)), Orders: m.Orders, Spent: m.Spent}
		if m.LastPurchaseOn != nil {
			member.LastPurchaseOn = m.LastPurchaseOn.Format(time.DateOnly)
		}
		out.Members = append(out.Members, member)
	}
	return out, nil
}

type segmentChoicesRequest struct{}

type segmentChoicesResponse struct {
	Cities []string `json:"cities"`
	Tags   []string `json:"tags"`
}

// Choices are the cities and tags the company's customers have, the most used
// first, for the rules to choose from.
func (s *Segments) Choices(ctx context.Context, _ segmentChoicesRequest) (segmentChoicesResponse, error) {
	out := segmentChoicesResponse{Cities: []string{}, Tags: []string{}}
	if err := s.company(ctx); err != nil {
		return out, err
	}
	var err error
	if s.shows(ctx, segmentColumns["city"]...) {
		if out.Cities, err = s.store.CustomerCities(ctx, maxSegmentValues); err != nil {
			return out, err
		}
	}
	if s.shows(ctx, segmentColumns["tag"]...) {
		out.Tags, err = s.store.CustomerTags(ctx, maxSegmentValues)
	}
	return out, err
}
