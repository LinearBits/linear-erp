// Package customerpage is the page a customer opens without an account to see
// their own invoices, orders, purchases, points and support tickets.
//
// The company's link names the company and opens nothing. The customer types
// their address there and, when it is on a card of the company, is emailed a
// link that works once and soon ends; staff can send the same link. Opening it
// starts a short visit. Everything a visit shows is read for the customer the
// visit was made for: a request never names a customer.
//
// The page is closed until the company opens it. It answers alike for an
// address that is on a card and one that is not.
package customerpage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	pluginID   = "customers"
	maxMessage = 500
)

var errNoPage = apperr.NotFoundMsg("This page is not available. Check the address with the company that gave it to you.")

// Service is the customer page of every company.
type Service struct {
	deps    pluginkit.ServiceDeps
	records *entityaccess.Service
}

// New returns the customer page over deps and registers its mail.
func New(deps pluginkit.ServiceDeps) *Service {
	s := &Service{deps: deps, records: entityaccess.FromDeps(deps)}
	if deps.Mail != nil {
		deps.Mail.Handle(linkMailKind, mailqueue.Handler{StillWanted: s.linkStillWanted, Settled: s.linkMailSettled, Forget: true})
	}
	return s
}

// Page is a company's customer page.
type Page struct {
	Link    string `json:"link"`
	Open    bool   `json:"open"`
	Message string `json:"message"`
}

// PageSettings is the page as its settings screen reads it.
type PageSettings struct {
	Page
	// EmailsOn: this server can send the links, without which nobody gets in.
	EmailsOn bool `json:"emails_on"`
}

// SavePageRequest opens or closes the page and sets its message.
type SavePageRequest struct {
	Open    bool   `json:"open"`
	Message string `json:"message"`
}

// companyPage is the page of ctx's company, nil when it never had one. lock
// holds it for the caller's transaction, so links are made one at a time.
func (s *Service) companyPage(ctx context.Context, lock bool) (*Page, error) {
	scope := tenant.FromContext(ctx)
	q := `SELECT link_token, is_open, message FROM customer_pages WHERE tenant_id = $1 AND company_id = $2`
	if lock {
		q += ` FOR UPDATE`
	}
	p := &Page{}
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, q, scope.TenantID, scope.CompanyID).Scan(&p.Link, &p.Open, &p.Message)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the customer page: %w", err)
	}
	return p, nil
}

// PageSettings returns the page, or the one a company starts from: closed, with
// no link yet.
func (s *Service) PageSettings(ctx context.Context) (*PageSettings, error) {
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	if page == nil {
		page = &Page{}
	}
	return &PageSettings{Page: *page, EmailsOn: s.canMail()}, nil
}

// canMail: the server sends mail and knows the address to put in it.
func (s *Service) canMail() bool {
	return s.deps.Mail.Available() && publicpage.Address(s.deps.Config, "") != ""
}

// SavePage stores the page. The link is made on the first save and is changed
// by ReplaceLink only.
func (s *Service) SavePage(ctx context.Context, p SavePageRequest) (*PageSettings, error) {
	p.Message = strings.TrimSpace(p.Message)
	if len([]rune(p.Message)) > maxMessage {
		return nil, apperr.Validation(fmt.Sprintf("keep the message under %d characters", maxMessage))
	}
	if p.Open && !s.canMail() {
		return nil, apperr.Conflict("Email is not set up on this server, so customers could not be sent their link.")
	}
	err := s.deps.TxMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		scope := tenant.FromContext(ctx)
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `INSERT INTO customer_pages (tenant_id, company_id, link_token, is_open, message, created_by_id, updated_by_id)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($6, ''))
			ON CONFLICT (tenant_id, company_id) DO UPDATE SET is_open = EXCLUDED.is_open, message = EXCLUDED.message,
				updated_by_id = EXCLUDED.updated_by_id, updated_at = now()`,
			scope.TenantID, scope.CompanyID, publicpage.NewToken(12), p.Open, p.Message, scope.UserID); err != nil {
			return apperr.Internal("save the customer page", err)
		}
		return s.audit(ctx, "Company", scope.CompanyID, "customer_page_saved", map[string]any{"open": p.Open})
	})
	if err != nil {
		return nil, err
	}
	return s.PageSettings(ctx)
}

// ReplaceLink gives the page a new address; the old one stops working at once,
// and with it the links in mails that name it. Visits that are going on stay.
func (s *Service) ReplaceLink(ctx context.Context) (*PageSettings, error) {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE customer_pages SET link_token = $3, updated_by_id = NULLIF($4, ''), updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID, publicpage.NewToken(12), scope.UserID)
	if err != nil {
		return nil, apperr.Internal("replace the address of the customer page", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, apperr.Validation("save the customer page first")
	}
	return s.PageSettings(ctx)
}

// open resolves the company's link to its open page.
func (s *Service) open(ctx context.Context, link string) (context.Context, *Page, error) {
	link = strings.TrimSpace(link)
	if len(link) < 12 || len(link) > 64 {
		return nil, nil, errNoPage
	}
	ctx, _, err := publicpage.Open(ctx, s.deps, pluginID, `SELECT tenant_id::text, company_id, id FROM customer_pages WHERE link_token = $1`, link, errNoPage)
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

// Welcome is the page before anybody is let in.
type Welcome struct {
	Company publicpage.CompanyCard `json:"company"`
	Message string                 `json:"message,omitempty"`
}

// Show returns the page behind the company's link.
func (s *Service) Show(ctx context.Context, link string) (*Welcome, error) {
	ctx, page, err := s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	card, _, err := publicpage.Card(ctx, s.deps)
	if err != nil {
		return nil, err
	}
	return &Welcome{Company: card, Message: page.Message}, nil
}

func (s *Service) audit(ctx context.Context, entity, id, action string, details map[string]any) error {
	scope := tenant.FromContext(ctx)
	return audit.Insert(ctx, db.Querier(ctx, s.deps.DB), audit.Entry{
		EntityType: entity, EntityID: id, Action: action, TenantID: scope.TenantID, CompanyID: scope.CompanyID, UserID: scope.UserID,
		PluginID: pluginID, Metadata: details, Timestamp: time.Now(),
	})
}

func (s *Service) authz() plugincaps.AuthorizationPort {
	return pluginkit.AuthorizationFromRegistry(s.deps.Registry)
}
