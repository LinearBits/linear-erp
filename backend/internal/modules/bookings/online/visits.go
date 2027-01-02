package online

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	bookingstypes "github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/visitmail"
)

// Request is what a visitor sends to book.
type Request struct {
	ServiceID string `json:"service_id"`
	Start     string `json:"start"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Notes     string `json:"notes"`
	// RequestID is made by the page once per booking, so sending the form
	// again returns the booking it made.
	RequestID string `json:"request_id"`
	// Website is hidden on the page: a program fills it in, a person does not.
	Website string `json:"website"`
}

func (r *Request) check() (time.Time, error) {
	r.Name, r.Phone, r.Notes, r.RequestID = mailqueue.SingleLine(r.Name), mailqueue.SingleLine(r.Phone), strings.TrimSpace(r.Notes), strings.TrimSpace(r.RequestID)
	email := mailqueue.ValidAddress(r.Email)
	start, err := time.Parse(time.RFC3339, strings.TrimSpace(r.Start))
	switch {
	case err != nil:
		return start, apperr.Validation("Choose a time.")
	case r.Name == "" || len([]rune(r.Name)) > 120:
		return start, apperr.Validation("Enter your name.")
	case email == "":
		return start, apperr.Validation("Enter your email address.")
	case len([]rune(r.Phone)) > 40:
		return start, apperr.Validation("Enter a shorter phone number.")
	case len([]rune(r.Notes)) > 1000:
		return start, apperr.Validation("Keep the note under 1000 characters.")
	case len(r.RequestID) < 16 || len(r.RequestID) > 64 || r.Website != "":
		return start, apperr.Validation("Reload the page and try again.")
	}
	r.Email = email
	digest := sha256.Sum256([]byte(r.RequestID))
	r.RequestID = hex.EncodeToString(digest[:])
	return start, nil
}

// Booked is a visit as its customer sees it.
type Booked struct {
	Company publicpage.CompanyCard `json:"company"`
	Service string                 `json:"service"`
	Start   string                 `json:"start"`
	End     string                 `json:"end"`
	// Status is booked, cancelled or done.
	Status string `json:"status"`
	// CanCancel and CanMove say whether it is still in time to; Why says why not.
	CanCancel bool   `json:"can_cancel"`
	CanMove   bool   `json:"can_move"`
	Why       string `json:"why,omitempty"`
	// FirstDay and LastDay bound the days it can be moved to.
	FirstDay string `json:"first_day,omitempty"`
	LastDay  string `json:"last_day,omitempty"`
	// Token opens the visit again. It is given once, to who just booked.
	Token string `json:"token,omitempty"`
	// Emailed: a confirmation is on its way.
	Emailed bool `json:"emailed,omitempty"`
	// Texted: so is one by text message.
	Texted bool `json:"texted,omitempty"`
}

var (
	errTaken = apperr.Conflict("That time was just taken. Choose another one.")
	errFull  = apperr.Conflict("This page cannot take your booking right now. Please contact us directly.")
)

// Book makes a booking on the page behind link. Bookings on one page are made
// one at a time, each for somebody free in the whole visit, and the database
// refuses a second one for the same person whoever writes it.
func (s *Service) Book(ctx context.Context, link string, req Request) (*Booked, error) {
	start, err := req.check()
	if err != nil {
		return nil, err
	}
	ctx, _, err = s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	var id, token string
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		page, err := s.companyPage(ctx, true)
		if err != nil {
			return err
		}
		if page == nil || !page.Open {
			return errNoPage
		}
		q := db.Querier(ctx, s.deps.DB)
		var email string
		err = q.QueryRow(ctx, `SELECT id, invitee_email, COALESCE(manage_token, '') FROM appointments
			WHERE tenant_id = $1 AND company_id = $2 AND online_request_id = $3`, scope.TenantID, scope.CompanyID, req.RequestID).Scan(&id, &email, &token)
		if err == nil {
			if !strings.EqualFold(email, req.Email) {
				return apperr.Validation("Reload the page and try again.")
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("look for the same request: %w", err)
		}
		var ahead, lately int
		if err := q.QueryRow(ctx, `SELECT
				count(*) FILTER (WHERE lower(invitee_email) = lower($3) AND status IN ('scheduled', 'confirmed') AND appointment_start > $4 AND NOT COALESCE(archived, false) AND NOT COALESCE(voided, false)),
				count(*) FILTER (WHERE created_at > now() - interval '1 hour')
			FROM appointments WHERE tenant_id = $1 AND company_id = $2 AND online_request_id IS NOT NULL`,
			scope.TenantID, scope.CompanyID, req.Email, s.deps.Now(ctx)).Scan(&ahead, &lately); err != nil {
			return fmt.Errorf("count online bookings: %w", err)
		}
		if ahead >= maxPerAddress || lately >= maxPerHour {
			return errFull
		}
		if err := s.mayWriteTo(ctx, req.Email); err != nil {
			return err
		}
		o, err := s.offerOf(ctx, page, req.ServiceID)
		if err != nil {
			return err
		}
		staff, err := s.staffFor(ctx, &o, start, "")
		if err != nil {
			return err
		}
		token = publicpage.NewToken(32)
		row, err := s.save(ctx, "", map[string]any{
			"name": req.Name, "status": "scheduled", "service_id": o.service, "staff_id": staff,
			"appointment_start": stamp(start), "appointment_end": stamp(start.Add(o.length)),
			"invitee_name": req.Name, "invitee_email": req.Email, "invitee_phone": req.Phone, "contact_phone": req.Phone,
			"invitee_notes": req.Notes, "description": req.Notes, "invitee_timezone": o.loc.String(), "booked_online": true,
		})
		if err != nil {
			return err
		}
		id = conv.AsString(row["id"])
		// The confirmation, written while the row was saved, may already have
		// given it a link.
		return q.QueryRow(ctx, `UPDATE appointments SET online_request_id = $4, manage_token = COALESCE(manage_token, $5)
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3 RETURNING manage_token`,
			scope.TenantID, scope.CompanyID, id, req.RequestID, token).Scan(&token)
	})
	if err != nil {
		return nil, err
	}
	out, err := s.visit(ctx, id)
	if err != nil {
		return nil, err
	}
	settings, err := bookingsettings.Load(ctx, s.deps.CRUD, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	out.Token, out.Emailed = token, settings.AppointmentEmails && s.deps.Mail.Available()
	if settings.AppointmentTexts && req.Phone != "" {
		if out.Texted, err = s.deps.Texts.Available(ctx); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// mayWriteTo refuses a change whose mail would be one too many for address
// today. Calling a visit off is never refused: each visit has one such mail.
func (s *Service) mayWriteTo(ctx context.Context, address string) error {
	if address == "" {
		return nil
	}
	sent, err := s.deps.Mail.CountTo(ctx, address, time.Now().Add(-24*time.Hour), visitmail.AnswerKinds("appointment")...)
	if err != nil {
		return err
	}
	if sent >= maxMailsADay {
		return errFull
	}
	return nil
}

// staffFor is who takes a booking at start, inside the transaction that makes
// it; except is the booking being moved.
func (s *Service) staffFor(ctx context.Context, o *offer, start time.Time, except string) (string, error) {
	day := start.In(o.loc)
	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, o.loc)
	if err := s.fill(ctx, o, from, from.AddDate(0, 0, 2), except); err != nil {
		return "", err
	}
	if !o.offers(start) {
		return "", errTaken
	}
	return o.freeStaff(start), nil
}

// save creates (id "") or updates an appointment through its entity service.
// Somebody at the front desk may have taken the time meanwhile: the slot guard
// then refuses the write.
func (s *Service) save(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	svc := crud.Get(bookingstypes.EntityAppointment)
	if svc == nil {
		return nil, apperr.Internal("appointments are unavailable", nil)
	}
	var row map[string]any
	var err error
	if id == "" {
		row, err = svc.Create(ctx, data)
	} else {
		row, err = svc.Update(ctx, id, data)
	}
	if err != nil && pgerr.IsCheckViolation(err) {
		return nil, errTaken
	}
	return row, err
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// visitRow is the stored booking behind a visit.
type visitRow struct {
	service, serviceName, staff, status, email string
	start, end                                 time.Time
}

func (s *Service) load(ctx context.Context, id string, lock bool) (visitRow, error) {
	scope := tenant.FromContext(ctx)
	var v visitRow
	q := `SELECT COALESCE(btrim(a.service_id), ''), COALESCE(b.name, ''), COALESCE(btrim(a.staff_id), ''),
			CASE WHEN COALESCE(a.archived, false) OR COALESCE(a.voided, false) THEN 'cancelled' ELSE a.status END,
			a.appointment_start, a.appointment_end, COALESCE(btrim(a.invitee_email), '')
		FROM appointments a LEFT JOIN booking_services b ON b.tenant_id = a.tenant_id AND b.company_id = a.company_id AND b.id = a.service_id
		WHERE a.tenant_id = $1 AND a.company_id = $2 AND a.id = $3 AND a.appointment_start IS NOT NULL`
	if lock {
		q += ` FOR UPDATE OF a`
	}
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, q, scope.TenantID, scope.CompanyID, id).Scan(&v.service, &v.serviceName, &v.staff, &v.status, &v.start, &v.end, &v.email)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, errNoBooking
	}
	if err != nil {
		return v, fmt.Errorf("read a booking: %w", err)
	}
	return v, nil
}

func (v visitRow) upcoming() bool { return v.status == "scheduled" || v.status == "confirmed" }

// kept reports a visit to come that staff or a workflow set back to a draft,
// until somebody confirms it.
func (v visitRow) kept(now time.Time) bool { return v.status == "draft" && v.start.After(now) }

// allowed says whether the customer may still cancel and move the visit, and
// why not.
func (s *Service) allowed(ctx context.Context, v visitRow, page *Page) (cancel, move bool, why string) {
	if v.kept(s.deps.Now(ctx)) {
		return false, false, "We still have to confirm this booking. Please contact us directly to change it."
	}
	if !v.upcoming() {
		return false, false, ""
	}
	notice := 0
	if page != nil {
		notice = page.NoticeHours
	}
	if s.deps.Now(ctx).Add(time.Duration(notice) * time.Hour).After(v.start) {
		return false, false, "It is too late to change this booking here. Please contact us directly."
	}
	return true, page != nil && page.Open && slices.Contains(page.ServiceIDs, v.service), ""
}

func (s *Service) visit(ctx context.Context, id string) (*Booked, error) {
	v, err := s.load(ctx, id, false)
	if err != nil {
		return nil, err
	}
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	card, loc, err := publicpage.Card(ctx, s.deps)
	if err != nil {
		return nil, err
	}
	out := &Booked{Company: card, Service: v.serviceName, Start: v.start.In(loc).Format(time.RFC3339), End: v.end.In(loc).Format(time.RFC3339), Status: "done"}
	if out.Service == "" {
		out.Service = "Appointment"
	}
	switch {
	case v.status == "cancelled" || v.status == "canceled":
		out.Status = "cancelled"
	case v.upcoming() || v.kept(s.deps.Now(ctx)):
		out.Status = "booked"
	}
	out.CanCancel, out.CanMove, out.Why = s.allowed(ctx, v, page)
	if out.CanMove {
		out.FirstDay, out.LastDay = page.days(s.deps.Now(ctx), loc)
	}
	return out, nil
}

// Visit returns the booking behind a customer's own link.
func (s *Service) Visit(ctx context.Context, token string) (*Booked, error) {
	ctx, id, err := s.booking(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.visit(ctx, id)
}

// movable is the offer a booking can be moved within: the same length, with
// the same person when it has one who still works here.
func (s *Service) movable(ctx context.Context, v visitRow, page *Page) (offer, error) {
	if _, move, why := s.allowed(ctx, v, page); !move {
		if why == "" {
			why = "This booking cannot be moved here. Please contact us directly."
		}
		return offer{}, apperr.Conflict(why)
	}
	o, err := s.offerOf(ctx, page, v.service)
	if err != nil {
		return offer{}, err
	}
	o.length = v.end.Sub(v.start)
	if v.staff != "" {
		rows, err := s.byID(ctx, "Employee", []string{v.staff})
		if err != nil {
			return offer{}, err
		}
		if person := rows[v.staff]; person != nil && working(person) {
			o.staff = []string{v.staff}
		}
	}
	return o, nil
}

// MoveTimes returns the times the booking behind token can be moved to.
func (s *Service) MoveTimes(ctx context.Context, token, day string, days int) ([]Day, error) {
	ctx, id, err := s.booking(ctx, token)
	if err != nil {
		return nil, err
	}
	v, err := s.load(ctx, id, false)
	if err != nil {
		return nil, err
	}
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	o, err := s.movable(ctx, v, page)
	if err != nil {
		return nil, err
	}
	return s.times(ctx, o, day, days, id)
}

// Move gives the booking behind token another time.
func (s *Service) Move(ctx context.Context, token, to string) (*Booked, error) {
	start, err := time.Parse(time.RFC3339, strings.TrimSpace(to))
	if err != nil {
		return nil, apperr.Validation("Choose a time.")
	}
	ctx, id, err := s.booking(ctx, token)
	if err != nil {
		return nil, err
	}
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		page, err := s.companyPage(ctx, true)
		if err != nil {
			return err
		}
		v, err := s.load(ctx, id, true)
		if err != nil {
			return err
		}
		if v.upcoming() && v.start.Equal(start) {
			return nil
		}
		o, err := s.movable(ctx, v, page)
		if err != nil {
			return err
		}
		if err := s.mayWriteTo(ctx, v.email); err != nil {
			return err
		}
		staff, err := s.staffFor(ctx, &o, start, id)
		if err != nil {
			return err
		}
		_, err = s.save(bookingstypes.ByCustomer(ctx), id, map[string]any{
			"appointment_start": stamp(start), "appointment_end": stamp(start.Add(o.length)), "staff_id": staff,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.visit(ctx, id)
}

// Cancel calls off the booking behind token. Asking again is not an error.
func (s *Service) Cancel(ctx context.Context, token string) (*Booked, error) {
	ctx, id, err := s.booking(ctx, token)
	if err != nil {
		return nil, err
	}
	v, err := s.load(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if v.upcoming() {
		page, err := s.companyPage(ctx, false)
		if err != nil {
			return nil, err
		}
		if cancel, _, why := s.allowed(ctx, v, page); !cancel {
			return nil, apperr.Conflict(why)
		}
		if _, err := s.appointments.CancelAppointment(bookingstypes.ByCustomer(ctx), id, canceledOnline); err != nil {
			return nil, err
		}
	}
	return s.visit(ctx, id)
}

// ManageURL is the customer's own link to a booking, for its emails: only
// while the company's page is open. The token is the address's fragment, which
// a browser sends to no server, so no access log holds it.
func (s *Service) ManageURL(ctx context.Context, appointment map[string]any) (string, error) {
	address := publicpage.Address(s.deps.Config, "/book/manage")
	id := conv.AsString(appointment["id"])
	if address == "" || id == "" {
		return "", nil
	}
	page, err := s.companyPage(ctx, false)
	if err != nil || page == nil || !page.Open {
		return "", err
	}
	scope := tenant.FromContext(ctx)
	var token string
	err = db.Querier(ctx, s.deps.DB).QueryRow(ctx, `UPDATE appointments SET manage_token = COALESCE(manage_token, $4)
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND booking_origin = 'erp' RETURNING manage_token`,
		scope.TenantID, scope.CompanyID, id, publicpage.NewToken(32)).Scan(&token)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("make the link of a booking: %w", err)
	}
	return address + "#" + token, nil
}
