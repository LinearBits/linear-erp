// Package companymail keeps the mail server a company sends through instead of
// the installation's shared address. It is used once a test mail went out
// through it, for everything the company sends to people: receipts, invoices,
// reminders, campaigns. Sign-in and invitation mail stays with the platform.
package companymail

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	dialTimeout = 10 * time.Second
	maxText     = 254
	// DefaultCampaignPerDay is what most mail providers let a small account send.
	DefaultCampaignPerDay = 400
	maxCampaignPerDay     = 100000
)

// ports are where mail servers take mail from a signed-in sender: 465 with
// TLS, the others with STARTTLS.
var ports = []int{465, 587, 2525}

var hostName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$`)

// Account is a company's mail server as its settings page shows it.
type Account struct {
	Host           string     `json:"host"`
	Port           int        `json:"port"`
	Username       string     `json:"username"`
	From           string     `json:"from_address"`
	CampaignPerDay int        `json:"campaign_per_day"`
	CheckedAt      time.Time  `json:"checked_at"`
	Problem        string     `json:"problem"`
	ProblemAt      *time.Time `json:"problem_at,omitempty"`
}

// Change is what a company fills in. A password left empty keeps the stored
// one, as long as it goes to the same server and user.
type Change struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	From           string `json:"from_address"`
	CampaignPerDay int    `json:"campaign_per_day"`
}

// Service keeps the accounts; it implements email.OwnServers.
type Service struct {
	pool  db.Pool
	box   *secretbox.Box
	audit audit.Writer
}

// New returns the service.
func New(cfg config.Config, pool db.Pool, writer audit.Writer) *Service {
	return &Service{pool: pool, box: secretbox.NewWithRotation(cfg.EncryptionKey, cfg.EncryptionKeysPrevious, "company-mail"), audit: writer}
}

type stored struct {
	Account
	sealed string
}

func (s *Service) load(ctx context.Context) (*stored, error) {
	if s == nil || s.pool == nil {
		return nil, nil //nolint:nilnil // No account is an answer.
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, nil //nolint:nilnil // Mail of the platform itself.
	}
	var a stored
	err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT host, port, username, password_sealed, from_address, campaign_per_day, checked_at, problem, problem_at
		FROM company_mail_accounts WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID).
		Scan(&a.Host, &a.Port, &a.Username, &a.sealed, &a.From, &a.CampaignPerDay, &a.CheckedAt, &a.Problem, &a.ProblemAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // No account is an answer.
	}
	if err != nil {
		return nil, fmt.Errorf("companymail: read the mail server: %w", err)
	}
	return &a, nil
}

// Get returns the account of the company in ctx, nil when it has none.
func (s *Service) Get(ctx context.Context) (*Account, error) {
	a, err := s.load(ctx)
	if err != nil || a == nil {
		return nil, err
	}
	return &a.Account, nil
}

func (s *Service) seal(ctx context.Context, password string) (string, error) {
	if password == "" {
		return "", nil
	}
	return s.box.Seal(password, tenant.FromContext(ctx).CompanyID)
}

func (s *Service) open(ctx context.Context, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	return s.box.Open(sealed, tenant.FromContext(ctx).CompanyID)
}

func sender(c Change) *email.Sender {
	return email.NewSender(email.Config{
		Host: c.Host, Port: c.Port, User: c.Username, Pass: c.Password, From: c.From,
		Dial: safehttp.Dialer(dialTimeout),
	})
}

// Own implements email.OwnServers.
func (s *Service) Own(ctx context.Context) (*email.Sender, error) {
	a, err := s.load(ctx)
	if err != nil || a == nil {
		return nil, err
	}
	password, err := s.open(ctx, a.sealed)
	if err != nil {
		s.note(ctx, "The stored password cannot be read any more. Enter it again.")
		return nil, fmt.Errorf("companymail: open the password: %w", err)
	}
	return sender(Change{Host: a.Host, Port: a.Port, Username: a.Username, Password: password, From: a.From}), nil
}

// Sent implements email.OwnServers: the settings page shows what is wrong with
// the server until a mail goes through again. A refused address is not the
// server's fault.
func (s *Service) Sent(ctx context.Context, err error) {
	switch {
	case err == nil:
		s.note(ctx, "")
	case !email.IsPermanent(err) && !errors.Is(err, context.Canceled):
		s.note(ctx, email.Problem(err))
	}
}

func (s *Service) note(ctx context.Context, problem string) {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE company_mail_accounts
		SET problem = $3, problem_at = CASE WHEN $3 = '' THEN NULL ELSE now() END, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND problem <> $3`, scope.TenantID, scope.CompanyID, problem); err != nil {
		logging.LogInfraFailure(ctx, "companymail.note_failed", "companymail.Service.note", "update", err)
	}
}

func invalid(field, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": field})
}

func clean(c Change) (Change, error) {
	c.Host = strings.ToLower(strings.TrimSpace(c.Host))
	c.Username = strings.TrimSpace(c.Username)
	c.From = strings.TrimSpace(c.From)
	local := safehttp.AllowPrivateIPs()
	switch {
	case !local && (len(c.Host) > maxText || !hostName.MatchString(c.Host)):
		return c, invalid("host", "enter the mail server's name, such as smtp.example.com")
	case !local && !slices.Contains(ports, c.Port):
		return c, invalid("port", "choose port 465, 587 or 2525")
	case len(c.Username) > maxText || strings.ContainsAny(c.Username, "\r\n"):
		return c, invalid("username", "enter the user name your mail provider gave you")
	case len(c.Password) > 512:
		return c, invalid("password", "the password is too long")
	}
	if parsed, err := mail.ParseAddress(c.From); err != nil || parsed.Address != c.From || len(c.From) > maxText {
		return c, invalid("from_address", "enter the email address your customers will see")
	}
	if c.CampaignPerDay == 0 {
		c.CampaignPerDay = DefaultCampaignPerDay
	}
	if c.CampaignPerDay < 1 || c.CampaignPerDay > maxCampaignPerDay {
		return c, invalid("campaign_per_day", fmt.Sprintf("enter a number from 1 to %d", maxCampaignPerDay))
	}
	return c, nil
}

// Save sends a test mail to the signed-in user through the server and keeps
// the account when it was taken.
func (s *Service) Save(ctx context.Context, companyName string, c Change) (*Account, error) {
	c, err := clean(c)
	if err != nil {
		return nil, err
	}
	before, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	if c.Password == "" && before != nil && before.sealed != "" {
		// The stored password only ever goes to the server it was entered for.
		if before.Host != c.Host || before.Port != c.Port || before.Username != c.Username {
			return nil, invalid("password", "enter the password again: the server or the user name changed")
		}
		if c.Password, err = s.open(ctx, before.sealed); err != nil {
			return nil, invalid("password", "the stored password cannot be read any more; enter it again")
		}
	}
	if (c.Username == "") != (c.Password == "") {
		return nil, invalid("password", "enter both the user name and the password")
	}
	scope := tenant.FromContext(ctx)
	var to string
	if err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT email FROM workspace_members WHERE tenant_id = $1 AND id = $2`, scope.TenantID, scope.UserID).Scan(&to); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("companymail: read the user: %w", err)
	}
	if to == "" {
		return nil, apperr.Validation("The test mail goes to your own email address, and your account has none.")
	}
	if err := s.test(ctx, companyName, to, c); err != nil {
		return nil, err
	}
	sealed, err := s.seal(ctx, c.Password)
	if err != nil {
		return nil, fmt.Errorf("companymail: seal the password: %w", err)
	}
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `INSERT INTO company_mail_accounts
			(tenant_id, company_id, host, port, username, password_sealed, from_address, campaign_per_day, saved_by_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''))
		ON CONFLICT (tenant_id, company_id) DO UPDATE SET host = EXCLUDED.host, port = EXCLUDED.port, username = EXCLUDED.username,
			password_sealed = EXCLUDED.password_sealed, from_address = EXCLUDED.from_address, campaign_per_day = EXCLUDED.campaign_per_day,
			saved_by_id = EXCLUDED.saved_by_id, checked_at = now(), problem = '', problem_at = NULL, updated_at = now()`,
		scope.TenantID, scope.CompanyID, c.Host, c.Port, c.Username, sealed, c.From, c.CampaignPerDay, scope.UserID); err != nil {
		return nil, fmt.Errorf("companymail: keep the mail server: %w", err)
	}
	s.audit.Write(ctx, "Company", scope.CompanyID, "mail_server_changed", map[string]any{
		"host": c.Host, "port": c.Port, "username": c.Username, "from_address": c.From,
	})
	return s.Get(ctx)
}

func (s *Service) test(ctx context.Context, companyName, to string, c Change) error {
	html, text, err := email.CompanyMail{
		Company: companyName, Heading: "Your mail server works",
		Intro:  []string{"This is a test. From now on " + companyName + " sends its email from " + c.From + "."},
		Footer: []string{companyName},
	}.Render()
	if err != nil {
		return err
	}
	sendCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	if _, err := sender(c).SendMessage(sendCtx, email.Message{
		To: []string{to}, FromName: companyName, Subject: "Test of your mail server", HTML: html, Text: text,
	}); err != nil {
		return apperr.Validation(email.Problem(err))
	}
	return nil
}

// Remove goes back to the installation's shared address.
func (s *Service) Remove(ctx context.Context) error {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.pool).Exec(ctx, `DELETE FROM company_mail_accounts WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID)
	if err != nil {
		return fmt.Errorf("companymail: remove the mail server: %w", err)
	}
	if tag.RowsAffected() > 0 {
		s.audit.Write(ctx, "Company", scope.CompanyID, "mail_server_removed", nil)
	}
	return nil
}
