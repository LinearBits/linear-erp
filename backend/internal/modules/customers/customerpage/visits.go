package customerpage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// visitLife is how long a visit lasts from the moment the link was opened.
const visitLife = time.Hour

var (
	errNoLink  = apperr.NotFoundMsg("This link does not work any more. It opens your page once. Ask for a new one.")
	errNoVisit = apperr.NotFoundMsg("Your visit has ended. Ask for a new link to come back.")
)

// visit is one customer's visit, open or about to be.
type visit struct {
	id, customerID, customer string
	ends                     time.Time
}

// visit reads a visit whose customer is still let in: the page is open, the
// card is neither blocked nor put away, and the address the link went to is
// still the one on it. where narrows it further, with the time now as $4.
func (s *Service) visit(ctx context.Context, id, where string) (*visit, error) {
	scope := tenant.FromContext(ctx)
	var v visit
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT v.id, v.customer_id, c.full_name, COALESCE(v.session_expires_at, v.link_expires_at)
		FROM customer_page_visits v
		JOIN customers c ON c.tenant_id = v.tenant_id AND c.company_id = v.company_id AND c.id = v.customer_id
		JOIN customer_pages p ON p.tenant_id = v.tenant_id AND p.company_id = v.company_id
		WHERE v.tenant_id = $1 AND v.company_id = $2 AND v.id = $3 AND v.ended_at IS NULL AND `+where+`
			AND lower(btrim(c.email)) = lower(btrim(v.email)) AND `+letIn,
		scope.TenantID, scope.CompanyID, id, s.deps.Now(ctx)).Scan(&v.id, &v.customerID, &v.customer, &v.ends)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read a visit to the customer page: %w", err)
	}
	return &v, nil
}

// Opened is a visit that began. Session is its token: the browser keeps it and
// names it with every request.
type Opened struct {
	Session string    `json:"session"`
	EndsAt  time.Time `json:"ends_at"`
}

// Open trades the token of an emailed link for a visit. The link is used up by
// one statement, so of two at the same moment one gets in. Under repeatable
// read a concurrent update fails with 40001, which answers the same not-found
// error as an already-used link instead of leaking a 429 busy response.
func (s *Service) Open(ctx context.Context, token, ip, device string) (*Opened, error) {
	if !publicpage.IsSecret(token) {
		return nil, errNoLink
	}
	ctx, id, err := publicpage.Open(ctx, s.deps, pluginID,
		`SELECT tenant_id::text, company_id, id FROM customer_page_visits WHERE link_hash = $1`, publicpage.Hash(token), errNoLink)
	if err != nil {
		return nil, err
	}
	v, err := s.visit(ctx, id, `v.opened_at IS NULL AND v.link_expires_at > $4`)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, errNoLink
	}
	scope, now := tenant.FromContext(ctx), s.deps.Now(ctx)
	session, hash := publicpage.NewSecret()
	out := &Opened{Session: session, EndsAt: now.Add(visitLife)}
	tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE customer_page_visits
		SET opened_at = $4, ip_address = NULLIF($5, ''), device = NULLIF($6, ''), session_hash = $7, session_expires_at = $8
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND opened_at IS NULL AND ended_at IS NULL AND link_expires_at > $4`,
		scope.TenantID, scope.CompanyID, id, now, ip, device, hash, out.EndsAt)
	if err != nil {
		if isConcurrentLinkUse(err) {
			return nil, errNoLink
		}
		return nil, fmt.Errorf("open a link to the customer page: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, errNoLink
	}
	return out, nil
}

func isConcurrentLinkUse(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}

// inside resolves the token of a visit to the company and the customer it is
// for.
func (s *Service) inside(ctx context.Context, session string) (context.Context, *visit, error) {
	if !publicpage.IsSecret(session) {
		return nil, nil, errNoVisit
	}
	ctx, id, err := publicpage.Open(ctx, s.deps, pluginID,
		`SELECT tenant_id::text, company_id, id FROM customer_page_visits WHERE session_hash = $1`, publicpage.Hash(session), errNoVisit)
	if err != nil {
		return nil, nil, err
	}
	v, err := s.visit(ctx, id, `v.session_expires_at > $4`)
	if err != nil {
		return nil, nil, err
	}
	if v == nil {
		return nil, nil, errNoVisit
	}
	return ctx, v, nil
}

// Leave ends the visit. Leaving one that has ended is no mistake.
func (s *Service) Leave(ctx context.Context, session string) (*AskAnswer, error) {
	ctx, v, err := s.inside(ctx, session)
	if apperr.IsNotFound(err) {
		return &AskAnswer{}, nil
	}
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE customer_page_visits SET ended_at = $4
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND ended_at IS NULL`, scope.TenantID, scope.CompanyID, v.id, s.deps.Now(ctx)); err != nil {
		return nil, fmt.Errorf("end a visit to the customer page: %w", err)
	}
	return &AskAnswer{}, nil
}

// States of a visit as staff read them.
const (
	stateSent    = "sent"    // the link was emailed and can be opened
	stateFailed  = "failed"  // the mail did not arrive
	stateExpired = "expired" // nobody opened the link in time
	stateInside  = "inside"  // the customer is on the page
	stateEnded   = "ended"
)

// VisitRecord is a link that was emailed to a customer and what became of it.
type VisitRecord struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	SentTo string `json:"sent_to"`
	SentAt string `json:"sent_at"`
	// SentBy is who of the staff sent it, empty when the customer asked for it.
	SentBy    string     `json:"sent_by,omitempty"`
	OpenedAt  *time.Time `json:"opened_at,omitempty"`
	IPAddress string     `json:"ip_address,omitempty"`
	Device    string     `json:"device,omitempty"`
	MailError string     `json:"mail_error,omitempty"`
}

// Visits are a customer's last visits. PageOpen is whether the company's page is
// open.
type Visits struct {
	PageOpen bool          `json:"page_open"`
	Visits   []VisitRecord `json:"visits"`
}

// List returns the customer's visits to whoever may see the customer.
func (s *Service) List(ctx context.Context, req CustomerRequest) (*Visits, error) {
	row, err := s.records.Open(ctx, "Customer", req.CustomerID)
	if err != nil {
		return nil, err
	}
	return s.visitsOf(ctx, conv.AsString(row["id"]))
}

// visitsOf lists them. Where a customer's address is hidden from the caller's
// role, so are the one the link went to and the one it was opened from.
func (s *Service) visitsOf(ctx context.Context, customerID string) (*Visits, error) {
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `SELECT v.id, v.email, v.created_at,
			COALESCE((SELECT COALESCE(NULLIF(u.full_name, ''), u.email) FROM workspace_members u WHERE u.id::text = v.created_by_id AND u.tenant_id = v.tenant_id), ''),
			v.opened_at, COALESCE(v.ip_address, ''), COALESCE(v.device, ''), v.mail_error,
			CASE WHEN v.ended_at IS NOT NULL OR v.session_expires_at <= $4 THEN '`+stateEnded+`'
				WHEN v.opened_at IS NOT NULL THEN '`+stateInside+`'
				WHEN v.mail_error <> '' THEN '`+stateFailed+`'
				WHEN v.link_expires_at <= $4 THEN '`+stateExpired+`'
				ELSE '`+stateSent+`' END
		FROM customer_page_visits v
		WHERE v.tenant_id = $1 AND v.company_id = $2 AND v.customer_id = $3
		ORDER BY v.created_at DESC, v.id LIMIT 20`, scope.TenantID, scope.CompanyID, customerID, s.deps.Now(ctx))
	if err != nil {
		return nil, fmt.Errorf("list the visits of a customer: %w", err)
	}
	out := &Visits{PageOpen: page != nil && page.Open}
	out.Visits, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (VisitRecord, error) {
		var v VisitRecord
		var sent time.Time
		err := row.Scan(&v.ID, &v.SentTo, &sent, &v.SentBy, &v.OpenedAt, &v.IPAddress, &v.Device, &v.MailError, &v.State)
		v.SentAt = sent.UTC().Format(time.RFC3339)
		if shown := plugincaps.ShownCustomerEmail(ctx, s.authz(), v.SentTo); shown != v.SentTo {
			v.SentTo, v.IPAddress = shown, ""
		}
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("list the visits of a customer: %w", err)
	}
	return out, nil
}

// End ends the customer's visit and the links that were not opened yet, at once.
func (s *Service) End(ctx context.Context, req CustomerRequest) (*Visits, error) {
	row, err := s.customerToEdit(ctx, req.CustomerID)
	if err != nil {
		return nil, err
	}
	id := conv.AsString(row["id"])
	err = s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		scope := tenant.FromContext(ctx)
		tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE customer_page_visits SET ended_at = $4
			WHERE tenant_id = $1 AND company_id = $2 AND customer_id = $3 AND ended_at IS NULL AND COALESCE(session_expires_at, link_expires_at) > $4`,
			scope.TenantID, scope.CompanyID, id, s.deps.Now(ctx))
		if err != nil {
			return fmt.Errorf("end the visits of a customer: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return s.audit(ctx, "Customer", id, "customer_page_visits_ended", map[string]any{"ended": tag.RowsAffected()})
	})
	if err != nil {
		return nil, err
	}
	return s.visitsOf(ctx, id)
}
