// Package online is the public booking page: a visitor with the company's link
// picks a service and a free time, and with the link in their confirmation
// changes or cancels that booking.
//
// The link is the only thing that names a company, and the page answers "not
// available" alike for a link that never existed, one that was replaced, a
// page that is switched off and a company without the bookings app. It shows
// services, free times and nothing about who else is booked.
package online

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/openinghours"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Page is a company's booking page.
type Page struct {
	Link        string   `json:"link"`
	Open        bool     `json:"open"`
	Hours       []Hours  `json:"hours"`
	StaffIDs    []string `json:"staff_ids"`
	ServiceIDs  []string `json:"service_ids"`
	SlotMinutes int      `json:"slot_minutes"`
	NoticeHours int      `json:"notice_hours"`
	DaysAhead   int      `json:"days_ahead"`
	Message     string   `json:"message"`
}

// PageSettings is the page as its settings screen reads it.
type PageSettings struct {
	Page
	// EmailsOn: customers get a confirmation and a reminder (Settings > Bookings).
	EmailsOn bool `json:"emails_on"`
}

const maxMessage = 500

const pageColumns = `link_token, is_open, hours, staff_ids, service_ids, slot_minutes, notice_hours, days_ahead, message`

func scanPage(row pgx.Row, more ...any) (*Page, error) {
	p := &Page{}
	if err := row.Scan(append([]any{
		&p.Link, &p.Open, &p.Hours, &p.StaffIDs, &p.ServiceIDs, &p.SlotMinutes, &p.NoticeHours, &p.DaysAhead, &p.Message,
	}, more...)...); err != nil {
		return nil, err
	}
	return p, nil
}

// companyPage is the page of ctx's company, nil when it never had one. lock
// holds it for the caller's transaction, so bookings made on it come one at a
// time.
func (s *Service) companyPage(ctx context.Context, lock bool) (*Page, error) {
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + pageColumns + ` FROM booking_pages WHERE tenant_id = $1 AND company_id = $2`
	if lock {
		q += ` FOR UPDATE`
	}
	page, err := scanPage(db.Querier(ctx, s.deps.DB).QueryRow(ctx, q, scope.TenantID, scope.CompanyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the booking page: %w", err)
	}
	return page, nil
}

// PageSettings returns the page, or the one a company starts from: closed,
// with no link yet.
func (s *Service) PageSettings(ctx context.Context) (*PageSettings, error) {
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	if page == nil {
		page = &Page{Hours: []Hours{}, StaffIDs: []string{}, ServiceIDs: []string{}, SlotMinutes: 30, NoticeHours: 2, DaysAhead: 30}
	}
	settings, err := bookingsettings.Load(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	return &PageSettings{Page: *page, EmailsOn: settings.AppointmentEmails && s.deps.Mail.Available()}, nil
}

// SavePage stores the page. The link is made on the first save and is changed
// by ReplaceLink only.
func (s *Service) SavePage(ctx context.Context, p Page) (*PageSettings, error) {
	var err error
	if p.Hours, err = openinghours.Check(p.Hours); err != nil {
		return nil, err
	}
	p.Message = strings.TrimSpace(p.Message)
	switch {
	case len([]rune(p.Message)) > maxMessage:
		return nil, apperr.Validation(fmt.Sprintf("keep the message under %d characters", maxMessage))
	case p.SlotMinutes < 5 || p.SlotMinutes > 240:
		return nil, apperr.Validation("offer a time every 5 to 240 minutes")
	case p.NoticeHours < 0 || p.NoticeHours > 336:
		return nil, apperr.Validation("ask for 0 to 336 hours of notice")
	case p.DaysAhead < 1 || p.DaysAhead > 365:
		return nil, apperr.Validation("take bookings 1 to 365 days ahead")
	}
	if p.ServiceIDs, err = s.known(ctx, "BookingService", p.ServiceIDs, func(row map[string]any) bool { return !unusable(row) }); err != nil {
		return nil, err
	}
	if p.StaffIDs, err = s.known(ctx, "Employee", p.StaffIDs, working); err != nil {
		return nil, err
	}
	if p.Open {
		switch {
		case len(p.ServiceIDs) == 0:
			return nil, apperr.Validation("choose at least one service before you open the page")
		case len(p.StaffIDs) == 0:
			return nil, apperr.Validation("choose who takes online bookings before you open the page")
		case len(p.Hours) == 0:
			return nil, apperr.Validation("give your opening hours before you open the page")
		}
	}
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `INSERT INTO booking_pages (tenant_id, company_id, `+pageColumns+`, created_by_id, updated_by_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, ''), NULLIF($12, ''))
		ON CONFLICT (tenant_id, company_id) DO UPDATE SET is_open = EXCLUDED.is_open, hours = EXCLUDED.hours,
			staff_ids = EXCLUDED.staff_ids, service_ids = EXCLUDED.service_ids, slot_minutes = EXCLUDED.slot_minutes,
			notice_hours = EXCLUDED.notice_hours, days_ahead = EXCLUDED.days_ahead, message = EXCLUDED.message,
			updated_by_id = EXCLUDED.updated_by_id, updated_at = now()`,
		scope.TenantID, scope.CompanyID, publicpage.NewToken(12), p.Open, p.Hours, p.StaffIDs, p.ServiceIDs, p.SlotMinutes,
		p.NoticeHours, p.DaysAhead, p.Message, scope.UserID); err != nil {
		return nil, apperr.Internal("save the booking page", err)
	}
	return s.PageSettings(ctx)
}

// ReplaceLink gives the page a new link; the old one stops working at once.
// The links customers have for their own bookings stay.
func (s *Service) ReplaceLink(ctx context.Context) (*PageSettings, error) {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE booking_pages SET link_token = $3, updated_by_id = NULLIF($4, ''), updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID, publicpage.NewToken(12), scope.UserID)
	if err != nil {
		return nil, apperr.Internal("replace the booking link", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, apperr.Validation("save the booking page first")
	}
	return s.PageSettings(ctx)
}

// known returns ids without blanks and repeats, in the given order, and
// refuses one that is not a usable record of this company.
func (s *Service) known(ctx context.Context, entity string, ids []string, usable func(map[string]any) bool) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	if len(out) > 200 {
		return nil, apperr.Validation("choose at most 200")
	}
	rows, err := s.byID(ctx, entity, out)
	if err != nil {
		return nil, err
	}
	for _, id := range out {
		if row := rows[id]; row == nil || !usable(row) {
			if entity == "Employee" {
				return nil, apperr.Validation("someone chosen for online bookings no longer works here; take them off the page")
			}
			return nil, apperr.Validation("a chosen service is no longer active; take it off the page")
		}
	}
	return out, nil
}

func (s *Service) byID(ctx context.Context, entity string, ids []string) (map[string]map[string]any, error) {
	rows, _, err := s.deps.CRUD.List(ctx, entity, map[string]any{"id": map[string]any{"$in": ids}, "__skip_total": true}, int32(len(ids)), 0)
	if err != nil {
		return nil, fmt.Errorf("read %s records: %w", entity, err)
	}
	out := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		out[conv.AsString(row["id"])] = row
	}
	return out, nil
}

func unusable(row map[string]any) bool {
	return conv.ToBool(row["archived"]) || conv.ToBool(row["voided"]) || !strings.EqualFold(conv.AsString(row["status"]), "active")
}

func working(row map[string]any) bool {
	status := strings.ToLower(strings.TrimSpace(conv.AsString(row["employment_status"])))
	return !conv.ToBool(row["archived"]) && status != "terminated" && status != "resigned" && status != "inactive"
}

// company resolves a page link to its company.
func (s *Service) company(ctx context.Context, link string) (context.Context, error) {
	link = strings.TrimSpace(link)
	if len(link) < 12 || len(link) > 64 {
		return nil, errNoPage
	}
	ctx, _, err := publicpage.Open(ctx, s.deps, pluginID, `SELECT tenant_id::text, company_id, id FROM booking_pages WHERE link_token = $1`, link, errNoPage)
	return ctx, err
}

// booking resolves the secret link of one booking, like company does a page.
func (s *Service) booking(ctx context.Context, token string) (context.Context, string, error) {
	token = strings.TrimSpace(token)
	if len(token) < 20 || len(token) > 128 {
		return nil, "", errNoBooking
	}
	return publicpage.Open(ctx, s.deps, pluginID,
		`SELECT tenant_id::text, company_id, id FROM appointments WHERE manage_token = $1 AND booking_origin = 'erp'`, token, errNoBooking)
}

const pluginID = "bookings"

var (
	errNoPage    = apperr.NotFoundMsg("This booking page is not available.")
	errNoBooking = apperr.NotFoundMsg("This booking link is not valid.")
)
