package customerpage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	linkMailKind = "customer_page_link"

	// askedLinkLife is how long a link the customer asked for works, and
	// sentLinkLife one that staff sent, which nobody is waiting for.
	askedLinkLife = 30 * time.Minute
	sentLinkLife  = 24 * time.Hour

	// maxLinksADay is how many links one address is emailed in a day, whoever
	// asks. Somebody who types another's address must not fill their inbox.
	maxLinksADay = 5
	// maxCards is how many cards with the same address get a link each.
	maxCards = 3

	// askTakes is how long asking for a link takes at least.
	askTakes = 400 * time.Millisecond

	// keptFor is how long the company sees who was sent a link and opened it.
	keptFor = 90 * 24 * time.Hour
)

// letIn is the condition under which card c, on page p, is shown to its
// customer. A blocked customer is not.
const letIn = `p.is_open AND c.deleted_at IS NULL AND NOT c.archived AND c.anonymized_at IS NULL AND COALESCE(c.status, '') <> 'blocked'`

type card struct{ id, name, email string }

// AskAnswer is the same whatever became of the request.
type AskAnswer struct {
	Sent bool `json:"sent"`
}

// Ask emails a link to the address when it is on a card of the company behind
// link. The answer does not say whether it is, nor does the time it takes.
func (s *Service) Ask(ctx context.Context, link, address string) (*AskAnswer, error) {
	if address = mailqueue.ValidAddress(address); address == "" {
		return nil, apperr.Validation("Enter your email address.")
	}
	ctx, page, err := s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	if !s.canMail() {
		return nil, apperr.Conflict("Links cannot be emailed right now. Ask the company for help.")
	}
	defer publicpage.AtLeast(ctx, time.Now(), askTakes)
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		cards, err := s.cardsOf(ctx, address)
		if err != nil || len(cards) == 0 {
			return err
		}
		if _, err := s.companyPage(ctx, true); err != nil {
			return err
		}
		sent, err := s.sentToday(ctx, address)
		if err != nil {
			return err
		}
		for _, c := range cards {
			if sent++; sent > maxLinksADay {
				break
			}
			if err := s.sendLink(ctx, page, c, askedLinkLife); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &AskAnswer{Sent: true}, nil
}

func (s *Service) sentToday(ctx context.Context, address string) (int, error) {
	return s.deps.Mail.CountTo(ctx, address, s.deps.Now(ctx).Add(-24*time.Hour), linkMailKind)
}

// cardsOf are the company's customers with this address.
func (s *Service) cardsOf(ctx context.Context, address string) ([]card, error) {
	scope := tenant.FromContext(ctx)
	rows, err := db.Querier(ctx, s.deps.DB).Query(ctx, `SELECT c.id, c.full_name, btrim(c.email)
		FROM customers c JOIN customer_pages p ON p.tenant_id = c.tenant_id AND p.company_id = c.company_id
		WHERE c.tenant_id = $1 AND c.company_id = $2 AND lower(btrim(c.email)) = lower($3) AND c.email <> '' AND `+letIn+`
		ORDER BY c.updated_at DESC, c.id LIMIT $4`, scope.TenantID, scope.CompanyID, address, maxCards)
	if err != nil {
		return nil, fmt.Errorf("find the customers of an address: %w", err)
	}
	cards, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (card, error) {
		var c card
		return c, row.Scan(&c.id, &c.name, &c.email)
	})
	if err != nil {
		return nil, fmt.Errorf("find the customers of an address: %w", err)
	}
	return cards, nil
}

// sendLink makes a link for c and queues its mail, in the caller's transaction.
func (s *Service) sendLink(ctx context.Context, page *Page, c card, life time.Duration) error {
	scope, now := tenant.FromContext(ctx), s.deps.Now(ctx)
	q := db.Querier(ctx, s.deps.DB)
	if _, err := q.Exec(ctx, `DELETE FROM customer_page_visits WHERE tenant_id = $1 AND company_id = $2 AND created_at < $3`,
		scope.TenantID, scope.CompanyID, now.Add(-keptFor)); err != nil {
		return fmt.Errorf("remove old visits to the customer page: %w", err)
	}
	token, hash := publicpage.NewSecret()
	expires := now.Add(life)
	var id string
	if err := q.QueryRow(ctx, `INSERT INTO customer_page_visits (tenant_id, company_id, customer_id, email, link_hash, link_expires_at, created_by_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8) RETURNING id`,
		scope.TenantID, scope.CompanyID, c.id, c.email, hash, expires, scope.UserID, now).Scan(&id); err != nil {
		return fmt.Errorf("make a link to the customer page: %w", err)
	}
	mail, err := s.linkMail(ctx, page, c, token, expires, life)
	if err != nil {
		return err
	}
	mail.DedupeKey, mail.ExpiresAt = linkMailKind+":"+id, expires
	_, err = s.deps.Mail.Enqueue(ctx, mail)
	return err
}

func (s *Service) linkMail(ctx context.Context, page *Page, c card, token string, expires time.Time, life time.Duration) (mailqueue.Mail, error) {
	company, err := mailqueue.LoadCompany(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return mailqueue.Mail{}, err
	}
	why := "You asked for a link to your page at " + company.Name + "."
	ignore := "If you did not ask for this link, ignore this email. Nobody gets in without it."
	if life == sentLinkLife {
		why = company.Name + " sent you a link to your own page."
		ignore = "Do not pass this email on. Whoever opens the link first sees your page."
	}
	html, text, err := email.CompanyMail{
		Company: company.Name, Heading: "Your page at " + company.Name,
		Intro:  []string{"Hello " + mailqueue.SingleLine(c.name) + ",", why},
		Button: email.MailButton{Label: "Open my page", URL: publicpage.Address(s.deps.Config, "/my/"+page.Link+"#"+token)},
		Outro: []string{
			"The link works once, until " + expires.In(company.Location).Format("15:04 on 2 Jan 2006") + ". You can always ask for a new one on the same page.",
			ignore,
		},
		Footer: company.Signature(),
	}.Render()
	if err != nil {
		return mailqueue.Mail{}, err
	}
	return mailqueue.Mail{
		Kind: linkMailKind, EntityType: "Customer", EntityID: c.id, To: c.email, FromName: company.Name, ReplyTo: company.Email,
		Subject: "Your page at " + company.Name, HTML: html, Text: text,
	}, nil
}

func visitOfMail(m mailqueue.Stored) string { return strings.TrimPrefix(m.DedupeKey, linkMailKind+":") }

// linkStillWanted: the address may have left the card since, or the page been
// closed.
func (s *Service) linkStillWanted(ctx context.Context, m mailqueue.Stored) (bool, error) {
	v, err := s.visit(ctx, visitOfMail(m), `v.opened_at IS NULL AND v.link_expires_at > $4`)
	return v != nil, err
}

// linkMailSettled keeps with the link why it never arrived.
func (s *Service) linkMailSettled(ctx context.Context, m mailqueue.Stored, outcome mailqueue.Outcome) error {
	if outcome.Status != mailqueue.StatusFailed {
		return nil
	}
	scope := tenant.FromContext(ctx)
	_, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE customer_page_visits SET mail_error = $4
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, visitOfMail(m), outcome.Reason)
	return err
}

// CustomerRequest names the customer a member of staff has open.
type CustomerRequest struct {
	CustomerID string `json:"customer_id"`
}

// customerToEdit opens the customer for a caller who may change it.
func (s *Service) customerToEdit(ctx context.Context, id string) (map[string]any, error) {
	row, err := s.records.Open(ctx, "Customer", id)
	if err != nil {
		return nil, err
	}
	if !s.records.InScopeFor(ctx, "Customer", row, plugincaps.ActionEdit) {
		return nil, apperr.Forbidden("record outside data scope")
	}
	return row, nil
}

// Send emails the customer a link to their page, for the member of staff they
// asked. It goes to the address on their card and nowhere else.
func (s *Service) Send(ctx context.Context, req CustomerRequest) (*Visits, error) {
	row, err := s.customerToEdit(ctx, req.CustomerID)
	if err != nil {
		return nil, err
	}
	id := conv.AsString(row["id"])
	if !s.canMail() {
		return nil, apperr.Conflict("Email is not set up on this server.")
	}
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		page, err := s.companyPage(ctx, true)
		if err != nil {
			return err
		}
		if page == nil || !page.Open {
			return apperr.Conflict("The customer page is closed. Open it first.")
		}
		c := card{id: id, name: conv.AsString(row["full_name"]), email: mailqueue.ValidAddress(conv.AsString(row["email"]))}
		if c.email == "" {
			return apperr.Conflict("There is no email address on this customer's card. Add one first.")
		}
		scope, open := tenant.FromContext(ctx), false
		err = db.Querier(ctx, s.deps.DB).QueryRow(ctx, `SELECT `+letIn+` FROM customers c
			JOIN customer_pages p ON p.tenant_id = c.tenant_id AND p.company_id = c.company_id
			WHERE c.tenant_id = $1 AND c.company_id = $2 AND c.id = $3`, scope.TenantID, scope.CompanyID, id).Scan(&open)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read who the customer page lets in: %w", err)
		}
		if !open {
			return apperr.Conflict("A blocked or archived customer has no page.")
		}
		sent, err := s.sentToday(ctx, c.email)
		if err != nil {
			return err
		}
		if sent >= maxLinksADay {
			return apperr.Conflict(fmt.Sprintf("This address was sent %d links in the last day. Try again tomorrow.", maxLinksADay))
		}
		if err := s.sendLink(ctx, page, c, sentLinkLife); err != nil {
			return err
		}
		return s.audit(ctx, "Customer", id, "customer_page_link_sent", nil)
	})
	if err != nil {
		return nil, err
	}
	return s.visitsOf(ctx, id)
}
