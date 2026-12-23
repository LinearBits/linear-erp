package online

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	bookingstypes "github.com/LinearBits/linear-erp/internal/modules/bookings/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Limits on what one page takes, on top of the per-address request limits:
// how many visits one email address may have ahead, how many mails a day the
// page may cause to one address (whoever types it need not own it), and how
// many bookings a page takes in an hour. A visitor who hits one is asked to
// call, without being told which.
const (
	maxPerAddress = 5
	maxMailsADay  = 10
	maxPerHour    = 60
	maxTimesDays  = 14
)

const canceledOnline = "Cancelled by the customer online"

// Appointments cancels a booking with the module's own rules.
type Appointments interface {
	CancelAppointment(ctx context.Context, id, reason string) (map[string]any, error)
}

// Service is the public booking page.
type Service struct {
	deps         pluginkit.ServiceDeps
	appointments Appointments
}

// New returns the booking page over deps.
func New(deps pluginkit.ServiceDeps, appointments Appointments) *Service {
	return &Service{deps: deps, appointments: appointments}
}

// CompanyCard is what the page shows of the company.
type CompanyCard struct {
	Name     string `json:"name"`
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	Address  string `json:"address,omitempty"`
	TimeZone string `json:"time_zone"`
}

// ServiceCard is one service on offer.
type ServiceCard struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	Minutes     int     `json:"minutes"`
	Price       float64 `json:"price,omitempty"`
}

// PublicPage is the page a visitor opens.
type PublicPage struct {
	Company  CompanyCard   `json:"company"`
	Currency string        `json:"currency,omitempty"`
	Message  string        `json:"message,omitempty"`
	Services []ServiceCard `json:"services"`
	FirstDay string        `json:"first_day"`
	LastDay  string        `json:"last_day"`
}

// Day is the free times of one company day.
type Day struct {
	Date  string   `json:"date"`
	Times []string `json:"times"`
}

// open resolves link to a page that takes bookings.
func (s *Service) open(ctx context.Context, link string) (context.Context, *Page, error) {
	ctx, err := s.company(ctx, link)
	if err != nil {
		return nil, nil, err
	}
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, nil, err
	}
	if page == nil || !page.Open {
		return nil, nil, errNoPage
	}
	return ctx, page, nil
}

func (s *Service) card(ctx context.Context) (CompanyCard, *time.Location, error) {
	company, err := mailqueue.LoadCompany(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return CompanyCard{}, nil, err
	}
	return CompanyCard{
		Name: company.Name, Phone: company.Phone, Email: company.Email, Address: company.Address, TimeZone: company.Location.String(),
	}, company.Location, nil
}

// Show returns the page behind link.
func (s *Service) Show(ctx context.Context, link string) (*PublicPage, error) {
	ctx, page, err := s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	card, loc, err := s.card(ctx)
	if err != nil {
		return nil, err
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	rows, err := s.byID(ctx, bookingstypes.EntityBookingService, page.ServiceIDs)
	if err != nil {
		return nil, err
	}
	first, last := page.days(s.deps.Now(ctx), loc)
	out := &PublicPage{
		Company: card, Currency: strings.TrimSpace(conv.AsString(company["currency"])), Message: page.Message, Services: []ServiceCard{},
		FirstDay: first, LastDay: last,
	}
	for _, id := range page.ServiceIDs {
		if row := rows[id]; row != nil && !unusable(row) {
			out.Services = append(out.Services, ServiceCard{
				ID: id, Name: conv.AsString(row["name"]), Description: conv.AsString(row["description"]),
				Minutes: int(serviceLength(row) / time.Minute), Price: conv.ToFloat64(row["price"]),
			})
		}
	}
	return out, nil
}

// days are the first and last company day the page takes bookings for.
func (p *Page) days(now time.Time, loc *time.Location) (first, last string) {
	today := companyday.Date(now, loc)
	return today.Format(time.DateOnly), today.AddDate(0, 0, p.DaysAhead).Format(time.DateOnly)
}

func serviceLength(row map[string]any) time.Duration {
	if minutes := conv.ToInt(row["duration_minutes"]); minutes > 0 {
		return time.Duration(minutes) * time.Minute
	}
	return 30 * time.Minute
}

// Times returns the free times of a service, days days from day (the first
// day the page takes, when empty).
func (s *Service) Times(ctx context.Context, link, serviceID, day string, days int) ([]Day, error) {
	ctx, page, err := s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	o, err := s.offerOf(ctx, page, serviceID)
	if err != nil {
		return nil, err
	}
	return s.times(ctx, o, day, days, "")
}

// offerOf is what a service on the page can be booked at, before the bookings
// already made are read (fill).
func (s *Service) offerOf(ctx context.Context, page *Page, serviceID string) (offer, error) {
	serviceID = strings.TrimSpace(serviceID)
	rows, err := s.byID(ctx, bookingstypes.EntityBookingService, []string{serviceID})
	if err != nil {
		return offer{}, err
	}
	row := rows[serviceID]
	if !slices.Contains(page.ServiceIDs, serviceID) || row == nil || unusable(row) {
		return offer{}, apperr.Validation("Choose one of the services on this page.")
	}
	o := s.offerWith(ctx, page)
	o.service, o.length, o.capacity, o.staff = serviceID, serviceLength(row), max(conv.ToInt(row["capacity"]), 1), page.StaffIDs
	return o, nil
}

func (s *Service) offerWith(ctx context.Context, page *Page) offer {
	loc := companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	now := s.deps.Now(ctx)
	last := now.In(loc).AddDate(0, 0, page.DaysAhead+1)
	return offer{
		capacity: 1, step: time.Duration(page.SlotMinutes) * time.Minute, hours: page.Hours, loc: loc,
		earliest: now.Add(time.Duration(page.NoticeHours) * time.Hour),
		latest:   time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, loc).Add(-time.Minute),
	}
}

func (s *Service) times(ctx context.Context, o offer, day string, days int, except string) ([]Day, error) {
	first := o.earliest.In(o.loc)
	if day = strings.TrimSpace(day); day != "" {
		asked, err := time.ParseInLocation(time.DateOnly, day, o.loc)
		if err != nil {
			return nil, apperr.Validation("Choose a day.")
		}
		first = asked
	}
	days = min(max(days, 1), maxTimesDays)
	first = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, o.loc)
	if err := s.fill(ctx, &o, first, first.AddDate(0, 0, days), except); err != nil {
		return nil, err
	}
	out := make([]Day, 0, days)
	for i := range days {
		date := first.AddDate(0, 0, i)
		d := Day{Date: date.Format(time.DateOnly), Times: []string{}}
		for _, start := range o.starts(date) {
			d.Times = append(d.Times, start.Format(time.RFC3339))
		}
		out = append(out, d)
	}
	return out, nil
}

// fill reads what is taken between from and to: bookings (but not except),
// approved leave, the days after somebody's last one and company holidays.
// Staff who left are taken off the offer.
func (s *Service) fill(ctx context.Context, o *offer, from, to time.Time, except string) error {
	scope := tenant.FromContext(ctx)
	people, err := s.byID(ctx, "Employee", o.staff)
	if err != nil {
		return err
	}
	o.staff = slices.DeleteFunc(slices.Clone(o.staff), func(id string) bool { return people[id] == nil || !working(people[id]) })
	if len(o.staff) == 0 {
		return nil
	}
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `SELECT COALESCE(btrim(staff_id), ''), COALESCE(btrim(service_id), ''), appointment_start, appointment_end
		FROM appointments
		WHERE tenant_id = $1 AND company_id = $2 AND status IN ('scheduled', 'confirmed') AND id <> $3
		  AND NOT COALESCE(voided, false) AND NOT COALESCE(archived, false)
		  AND appointment_start < $5 AND appointment_end > $4
		  AND (btrim(staff_id) = ANY($6) OR (COALESCE(btrim(staff_id), '') = '' AND booking_origin = 'erp'))`,
		scope.TenantID, scope.CompanyID, except, from, to, o.staff)
	if err != nil {
		return fmt.Errorf("read the booked times: %w", err)
	}
	o.taken, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (session, error) {
		var t session
		return t, row.Scan(&t.staff, &t.service, &t.start, &t.end)
	})
	if err != nil {
		return fmt.Errorf("read the booked times: %w", err)
	}
	leaves, _, err := s.deps.CRUD.List(ctx, "LeaveRequest", map[string]any{
		"employee_id": map[string]any{"$in": o.staff}, "status": "approved",
		"start_date": map[string]any{"$lt": to.Format(time.DateOnly)}, "end_date": map[string]any{"$gte": from.Format(time.DateOnly)},
		"__skip_total": true,
	}, 1000, 0)
	if err != nil {
		return fmt.Errorf("read who is on leave: %w", err)
	}
	for _, leave := range leaves {
		first, last := conv.ToTime(leave["start_date"]), conv.ToTime(leave["end_date"])
		o.taken = append(o.taken, session{
			staff: conv.AsString(leave["employee_id"]),
			start: time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, o.loc),
			end:   time.Date(last.Year(), last.Month(), last.Day()+1, 0, 0, 0, 0, o.loc),
		})
	}
	for _, id := range o.staff {
		if last := conv.ToTime(people[id]["termination_date"]); !last.IsZero() {
			o.taken = append(o.taken, session{staff: id, start: time.Date(last.Year(), last.Month(), last.Day()+1, 0, 0, 0, 0, o.loc), end: to.AddDate(0, 0, 1)})
		}
	}
	calendar, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.HRCalendarCapability)
	if err != nil || !ok {
		return err
	}
	days, err := calendar.CompanyWorkCalendar(ctx, scope.TenantID, scope.CompanyID, companyday.Date(from, o.loc), companyday.Date(to, o.loc))
	if err != nil {
		return fmt.Errorf("read the company holidays: %w", err)
	}
	o.closed = map[string]bool{}
	for day := range days.Holidays {
		o.closed[day.Format(time.DateOnly)] = true
	}
	return nil
}
