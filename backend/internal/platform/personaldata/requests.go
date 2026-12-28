package personaldata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	KindExport = "export"
	KindErase  = "erase"

	statusOpen      = "open"
	statusCompleted = "completed"
	statusRefused   = "refused"
)

// Request is one person's request for a copy or for erasure.
type Request struct {
	ID             string               `json:"id"`
	PersonKind     pluginkit.PersonKind `json:"person_kind"`
	PersonID       string               `json:"person_id"`
	PersonName     string               `json:"person_name"`
	Kind           string               `json:"kind"`
	Status         string               `json:"status"`
	ReceivedOn     string               `json:"received_on"`
	DueOn          string               `json:"due_on"`
	Note           string               `json:"note,omitempty"`
	RequestedByID  string               `json:"requested_by_id"`
	RequestedBy    string               `json:"requested_by,omitempty"`
	DecidedBy      string               `json:"decided_by,omitempty"`
	DecidedAt      *time.Time           `json:"decided_at,omitempty"`
	DecisionNote   string               `json:"decision_note,omitempty"`
	NamesKeptUntil *string              `json:"names_kept_until,omitempty"`
	Removed        []Held               `json:"removed"`
	CreatedAt      time.Time            `json:"created_at"`

	replacement string
	keepYears   int
	files       []string
	finishOn    *time.Time
}

// Held is what one kind of record keeps about the person.
type Held struct {
	Label   string `json:"label"`
	Records int64  `json:"records"`
	// NameStays is how many of them are documents whose name is kept for now.
	NameStays int64 `json:"name_stays,omitempty"`
}

const accountName = `COALESCE((SELECT COALESCE(NULLIF(u.full_name, ''), u.email) FROM workspace_members u WHERE u.id::text = %s AND u.tenant_id = r.tenant_id), '')`

var requestColumns = `r.id, r.person_kind, r.person_id, r.person_name, r.kind, r.status, r.received_on::text, r.due_on::text,
	COALESCE(r.note, ''), r.requested_by_id, ` + fmt.Sprintf(accountName, "r.requested_by_id") + `, ` + fmt.Sprintf(accountName, "r.decided_by_id") + `,
	r.decided_at, COALESCE(r.decision_note, ''), r.names_kept_until::text, r.result, r.created_at,
	COALESCE(r.replacement_name, ''), COALESCE(r.keep_names_years, 0), r.files_to_remove, r.finish_on`

func scanRequest(row pgx.Row) (Request, error) {
	r := Request{Removed: []Held{}}
	var result []byte
	err := row.Scan(&r.ID, &r.PersonKind, &r.PersonID, &r.PersonName, &r.Kind, &r.Status, &r.ReceivedOn, &r.DueOn,
		&r.Note, &r.RequestedByID, &r.RequestedBy, &r.DecidedBy, &r.DecidedAt, &r.DecisionNote, &r.NamesKeptUntil, &result, &r.CreatedAt,
		&r.replacement, &r.keepYears, &r.files, &r.finishOn)
	if err != nil {
		return r, err
	}
	var stored struct {
		Removed []Held `json:"removed"`
	}
	if err := json.Unmarshal(result, &stored); err != nil {
		return r, err
	}
	if stored.Removed != nil {
		r.Removed = stored.Removed
	}
	return r, nil
}

// NewRequest is what is recorded when a person asks.
type NewRequest struct {
	PersonKind pluginkit.PersonKind `json:"person_kind"`
	PersonID   string               `json:"person_id"`
	Kind       string               `json:"kind"`
	ReceivedOn string               `json:"received_on"`
	Note       string               `json:"note"`
}

// Create records a request. The same person asking for the same thing again
// while it is open returns that request.
func (s *Service) Create(ctx context.Context, in NewRequest) (Request, error) {
	in.PersonID, in.Note = strings.TrimSpace(in.PersonID), strings.TrimSpace(in.Note)
	if in.PersonKind != pluginkit.PersonCustomer && in.PersonKind != pluginkit.PersonEmployee {
		return Request{}, apperr.Validation("person_kind is customer or employee")
	}
	if in.Kind != KindExport && in.Kind != KindErase {
		return Request{}, apperr.Validation("kind is export or erase")
	}
	if in.PersonID == "" {
		return Request{}, apperr.Validation("choose the person")
	}
	if len(in.Note) > 2000 {
		return Request{}, apperr.Validation("the note can have at most 2000 characters")
	}
	scope := tenant.FromContext(ctx)
	today := s.today(ctx)
	received := today
	if in.ReceivedOn != "" {
		day, err := time.Parse(time.DateOnly, in.ReceivedOn)
		if err != nil {
			return Request{}, apperr.Validation("received_on is a date like 2026-01-31")
		}
		if day.After(today) {
			return Request{}, apperr.Validation("the request cannot have been received in the future")
		}
		received = day
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return Request{}, err
	}
	var out Request
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		list, err := tables(ctx, s.querier(ctx), in.PersonKind)
		if err != nil {
			return err
		}
		name, erased, err := s.person(ctx, list, in.PersonID, false)
		if err != nil {
			return err
		}
		if erased {
			return apperr.Conflict("this person's details were already erased")
		}
		var id string
		err = s.querier(ctx).QueryRow(ctx, `
			INSERT INTO privacy_requests (tenant_id, company_id, person_kind, person_id, person_name, kind, received_on, due_on, note, requested_by_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10)
			ON CONFLICT (tenant_id, company_id, person_kind, person_id, kind) WHERE status = 'open' DO NOTHING
			RETURNING id`,
			scope.TenantID, scope.CompanyID, in.PersonKind, in.PersonID, name, in.Kind,
			received, received.AddDate(0, 0, settings.AnswerDays), in.Note, scope.UserID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			out, err = scanRequest(s.querier(ctx).QueryRow(ctx, `SELECT `+requestColumns+` FROM privacy_requests r
				WHERE r.tenant_id = $1 AND r.company_id = $2 AND r.person_kind = $3 AND r.person_id = $4 AND r.kind = $5 AND r.status = 'open'`,
				scope.TenantID, scope.CompanyID, in.PersonKind, in.PersonID, in.Kind))
			return err
		}
		if err != nil {
			return err
		}
		if out, err = s.load(ctx, id, false); err != nil {
			return err
		}
		if err := announceCreated(ctx, out); err != nil {
			return err
		}
		return s.audit(ctx, "PrivacyRequest", id, "create", map[string]any{"kind": in.Kind, "person_kind": in.PersonKind, "person_id": in.PersonID})
	})
	return out, err
}

func (s *Service) today(ctx context.Context) time.Time {
	return companyToday(ctx, s.companies, s.now())
}

func (s *Service) load(ctx context.Context, id string, lock bool) (Request, error) {
	scope := tenant.FromContext(ctx)
	query := `SELECT ` + requestColumns + ` FROM privacy_requests r WHERE r.tenant_id = $1 AND r.company_id = $2 AND r.id = $3`
	if lock {
		query += ` FOR UPDATE OF r`
	}
	r, err := scanRequest(s.querier(ctx).QueryRow(ctx, query, scope.TenantID, scope.CompanyID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return r, apperr.NotFound("PrivacyRequest", id)
	}
	return r, err
}

// person reads how the person is called and whether they were erased.
func (s *Service) person(ctx context.Context, list []personalTable, id string, lock bool) (name string, erased bool, err error) {
	table, err := personTable(list)
	if err != nil {
		return "", false, err
	}
	scope := tenant.FromContext(ctx)
	query := pgkit.FormatSQL(`SELECT COALESCE(t.%s, ''), t.anonymized_at IS NOT NULL FROM %s t WHERE t.tenant_id = $1 AND t.company_id = $2 AND t.id = $3`,
		pgkit.LiteralSQL(pgx.Identifier{table.Names[0]}.Sanitize()), pgkit.LiteralSQL(table.quoted())).SQL()
	if lock {
		query += ` FOR UPDATE`
	}
	err = s.querier(ctx).QueryRow(ctx, query, scope.TenantID, scope.CompanyID, id).Scan(&name, &erased)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, apperr.NotFound(string(table.Of), id)
	}
	return name, erased, err
}

// Page is a part of the request list.
type Page struct {
	Requests []Request `json:"requests"`
	Total    int       `json:"total"`
	Open     int       `json:"open"`
	Overdue  int       `json:"overdue"`
}

const pageSize = 50

// List returns the company's requests, the open ones first and the one that is
// due soonest at the top.
func (s *Service) List(ctx context.Context, status string, offset int) (Page, error) {
	switch status {
	case "", statusOpen, statusCompleted, statusRefused:
	default:
		return Page{}, apperr.Validation("status is open, completed or refused")
	}
	scope := tenant.FromContext(ctx)
	page := Page{Requests: []Request{}}
	if err := s.querier(ctx).QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE $3 = '' OR status = $3), count(*) FILTER (WHERE status = 'open'),
		       count(*) FILTER (WHERE status = 'open' AND due_on < $4)
		  FROM privacy_requests WHERE tenant_id = $1 AND company_id = $2`,
		scope.TenantID, scope.CompanyID, status, s.today(ctx)).Scan(&page.Total, &page.Open, &page.Overdue); err != nil {
		return page, err
	}
	rows, err := s.querier(ctx).Query(ctx, `SELECT `+requestColumns+` FROM privacy_requests r
		WHERE r.tenant_id = $1 AND r.company_id = $2 AND ($3 = '' OR r.status = $3)
		ORDER BY (r.status = 'open') DESC, CASE WHEN r.status = 'open' THEN r.due_on END, r.created_at DESC, r.id
		LIMIT $4 OFFSET $5`, scope.TenantID, scope.CompanyID, status, pageSize, max(offset, 0))
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return page, err
		}
		page.Requests = append(page.Requests, r)
	}
	return page, rows.Err()
}

// Details is a request with what the company keeps about the person and what
// stands in the way of erasing them.
type Details struct {
	Request
	Held     []Held   `json:"held"`
	Blockers []string `json:"blockers"`
	// Replacement and KeepNamesYears are the company's settings an erasure would
	// use now.
	Replacement    string `json:"replacement"`
	KeepNamesYears int    `json:"keep_names_years"`
}

// Get returns a request and, while it is open, what answering it would cover.
func (s *Service) Get(ctx context.Context, id string) (Details, error) {
	out := Details{Held: []Held{}, Blockers: []string{}}
	request, err := s.load(ctx, id, false)
	if err != nil {
		return out, err
	}
	out.Request = request
	settings, err := s.Settings(ctx)
	if err != nil {
		return out, err
	}
	out.Replacement, out.KeepNamesYears = settings.replacement(request.PersonKind), settings.KeepNamesYears
	if request.Status != statusOpen {
		return out, nil
	}
	list, err := tables(ctx, s.querier(ctx), request.PersonKind)
	if err != nil {
		return out, err
	}
	accounts, err := s.accounts(ctx, list, request.PersonID)
	if err != nil {
		return out, err
	}
	totals := heldTotals{}
	for _, t := range list {
		if request.Kind == KindExport && t.OnlyNamed {
			continue
		}
		var stays string
		if t.Document != "" && request.Kind == KindErase && settings.KeepNamesYears > 0 {
			stays = "count(*) FILTER (WHERE " + t.documentDay() + " > $5)"
		} else {
			stays = "count(*) FILTER (WHERE $5::date IS NULL)"
		}
		var held Held
		held.Label = t.Label
		// #nosec G201 -- declared by the module that owns the table.
		if err := s.querier(ctx).QueryRow(ctx, `SELECT count(*), `+stays+` `+t.from(),
			scope(ctx), request.PersonID, accounts, companyScope(ctx), s.keptSince(ctx, settings.KeepNamesYears)).Scan(&held.Records, &held.NameStays); err != nil {
			return out, fmt.Errorf("count %s: %w", t.Table, err)
		}
		totals.add(held)
	}
	out.Held = totals.list
	if request.Kind == KindErase {
		out.Blockers, err = s.blockers(ctx, list, request.PersonID, accounts)
	}
	return out, err
}

func scope(ctx context.Context) string        { return tenant.FromContext(ctx).TenantID }
func companyScope(ctx context.Context) string { return tenant.FromContext(ctx).CompanyID }

// keptSince is the first day whose documents keep their names.
func (s *Service) keptSince(ctx context.Context, years int) time.Time {
	return s.today(ctx).AddDate(-years, 0, 0)
}

// heldTotals adds up the tables that share a label, in the order they came.
type heldTotals struct{ list []Held }

func (h *heldTotals) add(held Held) {
	if held.Records == 0 {
		return
	}
	for i := range h.list {
		if h.list[i].Label == held.Label {
			h.list[i].Records += held.Records
			h.list[i].NameStays += held.NameStays
			return
		}
	}
	h.list = append(h.list, held)
}

// accounts lists the person's sign-in accounts. It is never nil.
func (s *Service) accounts(ctx context.Context, list []personalTable, personID string) ([]string, error) {
	out := []string{}
	for _, t := range list {
		if !t.Account {
			continue
		}
		ids, err := s.ids(ctx, t, personID, []string{}, "", 0)
		if err != nil {
			return nil, err
		}
		out = append(out, ids...)
	}
	return out, nil
}

// ids finds the person's rows in a table. extra is a further condition, limit 0
// is no limit.
func (s *Service) ids(ctx context.Context, t personalTable, personID string, accounts []string, extra string, limit int, args ...any) ([]string, error) {
	query := `SELECT t.id::text ` + t.from() + extra
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}
	rows, err := s.querier(ctx).Query(ctx, query, append([]any{scope(ctx), personID, accounts, companyScope(ctx)}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("find rows of %s: %w", t.Table, err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("find rows of %s: %w", t.Table, err)
	}
	return found, nil
}

// blockers lists why the person cannot be erased yet.
func (s *Service) blockers(ctx context.Context, list []personalTable, personID string, accounts []string) ([]string, error) {
	out := []string{}
	for _, t := range list {
		for _, blocker := range t.Blockers {
			var n int64
			// #nosec G201 -- declared by the module that owns the table.
			if err := s.querier(ctx).QueryRow(ctx, `SELECT count(*) `+t.from()+` AND (`+blocker.Where+`)`,
				scope(ctx), personID, accounts, companyScope(ctx)).Scan(&n); err != nil {
				return nil, fmt.Errorf("check %s: %w", t.Table, err)
			}
			switch {
			case n == 0:
			case strings.Contains(blocker.Reason, "%d"):
				out = append(out, fmt.Sprintf(blocker.Reason, n))
			default:
				out = append(out, blocker.Reason)
			}
		}
	}
	return out, nil
}

// Refuse closes a request without doing what was asked. The person is owed the
// reason.
func (s *Service) Refuse(ctx context.Context, id, reason string) (Request, error) {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < minReason {
		return Request{}, apperr.Validation("say why the request is refused (at least 3 characters)")
	}
	if err := checkReason(reason); err != nil {
		return Request{}, err
	}
	var out Request
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		request, err := s.load(ctx, id, true)
		if err != nil {
			return err
		}
		if request.Status != statusOpen {
			return errDecided
		}
		if _, err := s.querier(ctx).Exec(ctx, `
			UPDATE privacy_requests SET status = 'refused', decided_by_id = $3, decided_at = $4, decision_note = $5, updated_at = now()
			 WHERE tenant_id = $1 AND id = $2`, scope(ctx), id, tenant.FromContext(ctx).UserID, s.now(), reason); err != nil {
			return err
		}
		if out, err = s.load(ctx, id, false); err != nil {
			return err
		}
		if err := announceDecided(ctx, request, statusRefused); err != nil {
			return err
		}
		return s.audit(ctx, "PrivacyRequest", id, "refuse", map[string]any{"kind": request.Kind, "person_id": request.PersonID})
	})
	return out, err
}

const (
	minReason = 3
	maxReason = 1000
)

func checkReason(reason string) error {
	if len([]rune(reason)) > maxReason {
		return apperr.Validation("the reason can have at most 1000 characters")
	}
	return nil
}

var errDecided = apperr.Conflict("this request was already answered")
