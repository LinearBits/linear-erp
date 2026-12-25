// Package companytext keeps the Twilio account a company texts its customers
// from, counts what it sends in a day and remembers the phones that answered
// STOP. A company brings its own account: a sender shared between companies
// would let one customer's STOP silence every other company, and the networks
// want to know which business a number belongs to.
package companytext

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/phone"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/countrydefaults"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// DefaultPerDay keeps a mistake from costing a small shop much.
	DefaultPerDay = 200
	maxPerDay     = 10000
	// RepliesPath is where Twilio posts what customers answer, below the
	// public API.
	RepliesPath = "/text-replies/"
)

var (
	accountSID       = regexp.MustCompile(`^AC[0-9a-fA-F]{32}$`)
	messagingService = regexp.MustCompile(`^MG[0-9a-fA-F]{32}$`)
	senderNumber     = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	// senderName is a name instead of a number, which many countries allow.
	// Nobody can answer it.
	senderName = regexp.MustCompile(`^[A-Za-z0-9 ]{2,11}$`)
	hasLetter  = regexp.MustCompile(`[A-Za-z]`)
)

// Account is a company's text message account as its settings page shows it.
type Account struct {
	AccountSID string `json:"account_sid"`
	Sender     string `json:"sender"`
	PerDay     int    `json:"per_day"`
	// OrderTexts: guests are texted about their online orders.
	OrderTexts bool `json:"order_texts"`
	// ReplyURL is where Twilio is to send what customers answer; "" on a server
	// that does not know its own address.
	ReplyURL string `json:"reply_url"`
	// TakesReplies is false for a sender name: nobody can answer STOP to it.
	TakesReplies bool       `json:"takes_replies"`
	CheckedAt    time.Time  `json:"checked_at"`
	Problem      string     `json:"problem"`
	ProblemAt    *time.Time `json:"problem_at,omitempty"`
	SentToday    int        `json:"sent_today"`
	Stopped      int        `json:"stopped"`
}

// Change is what a company fills in. A token left empty keeps the stored one,
// as long as it belongs to the same account.
type Change struct {
	AccountSID string `json:"account_sid"`
	AuthToken  string `json:"auth_token"`
	Sender     string `json:"sender"`
	PerDay     int    `json:"per_day"`
	OrderTexts bool   `json:"order_texts"`
	// TestTo gets a test text before a new account, token or sender is kept,
	// and whenever it is given.
	TestTo string `json:"test_to"`
}

// Service keeps the accounts.
type Service struct {
	pool   db.Pool
	box    *secretbox.Box
	audit  audit.Writer
	client *sms.Client
	origin string
	now    func() time.Time
}

// New returns the service; its texts leave through egress.
func New(cfg config.Config, pool db.Pool, writer audit.Writer, egress sms.Doer) *Service {
	return &Service{
		pool: pool, audit: writer, client: sms.NewClient(egress), origin: cfg.WebOrigin(), now: time.Now,
		box: secretbox.NewWithRotation(cfg.EncryptionKey, cfg.EncryptionKeysPrevious, "company-text"),
	}
}

// WithClock makes the service count its days by now. Tests use it.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

type stored struct {
	Account
	sealed   string
	replyKey string
}

func (s *Service) load(ctx context.Context) (*stored, error) {
	if s == nil || s.pool == nil {
		return nil, nil //nolint:nilnil // No account is an answer.
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, nil //nolint:nilnil // Nothing of the platform itself is texted.
	}
	var a stored
	err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT account_sid, auth_token_sealed, sender, per_day, order_texts, reply_key, checked_at, problem, problem_at
		FROM company_text_accounts WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID).
		Scan(&a.AccountSID, &a.sealed, &a.Sender, &a.PerDay, &a.OrderTexts, &a.replyKey, &a.CheckedAt, &a.Problem, &a.ProblemAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // No account is an answer.
	}
	if err != nil {
		return nil, fmt.Errorf("companytext: read the text account: %w", err)
	}
	a.TakesReplies = !senderName.MatchString(a.Sender) || messagingService.MatchString(a.Sender)
	a.ReplyURL = s.replyURL(a.replyKey)
	return &a, nil
}

func (s *Service) replyURL(key string) string {
	if s.origin == "" || key == "" {
		return ""
	}
	return s.origin + "/api/v1/public" + RepliesPath + key
}

// Get returns the account of the company in ctx with today's count, nil when
// it has none.
func (s *Service) Get(ctx context.Context) (*Account, error) {
	a, err := s.load(ctx)
	if err != nil || a == nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	if err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT
			COALESCE((SELECT sent FROM company_text_days WHERE tenant_id = $1 AND company_id = $2 AND day = $3::date), 0),
			(SELECT count(*) FROM text_stops WHERE tenant_id = $1 AND company_id = $2)`,
		scope.TenantID, scope.CompanyID, s.now().UTC()).Scan(&a.SentToday, &a.Stopped); err != nil {
		return nil, fmt.Errorf("companytext: count the texts of today: %w", err)
	}
	return &a.Account, nil
}

// On reports whether the company in ctx can text at all.
func (s *Service) On(ctx context.Context) (bool, error) {
	a, err := s.load(ctx)
	return a != nil, err
}

// OrderTexts reports whether the company texts guests about online orders.
func (s *Service) OrderTexts(ctx context.Context) (bool, error) {
	a, err := s.load(ctx)
	return a != nil && a.OrderTexts, err
}

// Sending is what a text leaves with.
type Sending struct {
	Account sms.Account
	PerDay  int
}

// ErrNoAccount: the company has no text account (any more).
var ErrNoAccount = errors.New("companytext: the company has no text message account")

// StopHint is how a text of the company in ctx says it can be stopped: empty
// when the sender is a name, which nobody can answer.
func (s *Service) StopHint(ctx context.Context) (string, error) {
	a, err := s.load(ctx)
	if err != nil || a == nil || !a.TakesReplies {
		return "", err
	}
	return sms.StopHint, nil
}

// Own returns the account the company in ctx sends from.
func (s *Service) Own(ctx context.Context) (*Sending, error) {
	a, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrNoAccount
	}
	token, err := s.box.Open(a.sealed, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		s.note(ctx, "The stored auth token cannot be read any more. Enter it again.")
		return nil, fmt.Errorf("companytext: open the auth token: %w", err)
	}
	return &Sending{Account: sms.Account{SID: a.AccountSID, Token: token, Sender: a.Sender}, PerDay: a.PerDay}, nil
}

// Send hands one text of the company in ctx to Twilio and keeps on its
// settings page what is wrong with the account until a text goes through
// again. A refused number is not the account's fault.
func (s *Service) Send(ctx context.Context, account sms.Account, to, body string) (string, error) {
	sid, err := s.client.Send(ctx, account, to, body)
	switch {
	case err == nil:
		s.note(ctx, "")
	case sms.ProblemOf(err) == sms.ProblemAccount:
		s.note(ctx, problemText(err))
	}
	return sid, err
}

// problemText is a refusal with Twilio's own words, for whoever set the
// account up.
func problemText(err error) string {
	text := sms.Reason(err)
	var refusal *sms.Error
	if errors.As(err, &refusal) && strings.TrimSpace(refusal.Message) != "" {
		said := strings.Join(strings.Fields(refusal.Message), " ")
		if runes := []rune(said); len(runes) > 200 {
			said = string(runes[:200]) + "…"
		}
		text += " Twilio says: " + said
	}
	return text
}

func (s *Service) note(ctx context.Context, problem string) {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `UPDATE company_text_accounts
		SET problem = $3, problem_at = CASE WHEN $3 = '' THEN NULL ELSE now() END, updated_at = now()
		WHERE tenant_id = $1 AND company_id = $2 AND problem <> $3`, scope.TenantID, scope.CompanyID, problem); err != nil {
		logging.LogInfraFailure(ctx, "companytext.note_failed", "companytext.Service.note", "update", err)
	}
}

func invalid(field, message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"field": field})
}

func clean(c Change) (Change, error) {
	c.AccountSID = strings.TrimSpace(c.AccountSID)
	c.AuthToken = strings.TrimSpace(c.AuthToken)
	c.Sender = strings.TrimSpace(c.Sender)
	if compact := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(c.Sender); senderNumber.MatchString(compact) {
		c.Sender = compact
	}
	switch {
	case !accountSID.MatchString(c.AccountSID):
		return c, invalid("account_sid", "enter the Account SID from your Twilio console: it starts with AC and has 34 characters")
	case c.AuthToken != "" && (len(c.AuthToken) < 16 || len(c.AuthToken) > 128 || strings.ContainsAny(c.AuthToken, " \t\r\n")):
		return c, invalid("auth_token", "enter the Auth Token from your Twilio console")
	case !senderNumber.MatchString(c.Sender) && !messagingService.MatchString(c.Sender) && (!senderName.MatchString(c.Sender) || !hasLetter.MatchString(c.Sender)):
		return c, invalid("sender", "enter your Twilio phone number with its country code, such as +15550103000, a Messaging Service SID that starts with MG, or a sender name of up to 11 letters and digits")
	}
	if c.PerDay == 0 {
		c.PerDay = DefaultPerDay
	}
	if c.PerDay < 1 || c.PerDay > maxPerDay {
		return c, invalid("per_day", fmt.Sprintf("enter a number from 1 to %d", maxPerDay))
	}
	return c, nil
}

// Region is the ISO code of a company's country as it is stored, "" when it
// names none this server knows.
func Region(country string) string {
	found, ok := countrydefaults.Lookup(country)
	if !ok {
		return ""
	}
	return found.ISO2
}

// Save keeps the account. A new account, token or sender is kept only after a
// test text went out through it to TestTo.
func (s *Service) Save(ctx context.Context, companyName, country string, c Change) (*Account, error) {
	c, err := clean(c)
	if err != nil {
		return nil, err
	}
	before, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	test := before == nil || c.AuthToken != "" || before.AccountSID != c.AccountSID || before.Sender != c.Sender || strings.TrimSpace(c.TestTo) != ""
	if c.AuthToken == "" {
		// The stored token only ever goes to the account it was entered for.
		if before == nil || before.AccountSID != c.AccountSID {
			return nil, invalid("auth_token", "enter the Auth Token of this account")
		}
		if c.AuthToken, err = s.box.Open(before.sealed, scope.CompanyID); err != nil {
			return nil, invalid("auth_token", "the stored Auth Token cannot be read any more; enter it again")
		}
	}
	if test {
		to, ok := phone.E164(c.TestTo, Region(country))
		if !ok {
			return nil, invalid("test_to", "enter a mobile number for the test text, with its country code, such as +15550103000")
		}
		body := sms.Compose(companyName, "This is a test. Your text messages are set up.")
		if _, err := s.client.Send(ctx, sms.Account{SID: c.AccountSID, Token: c.AuthToken, Sender: c.Sender}, to, body); err != nil {
			return nil, apperr.Validation("The test text was not sent, so nothing was saved. " + problemText(err))
		}
	}
	sealed, err := s.box.Seal(c.AuthToken, scope.CompanyID)
	if err != nil {
		return nil, fmt.Errorf("companytext: seal the auth token: %w", err)
	}
	key, err := newReplyKey()
	if err != nil {
		return nil, err
	}
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `INSERT INTO company_text_accounts
			(tenant_id, company_id, account_sid, auth_token_sealed, sender, per_day, order_texts, reply_key, saved_by_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''))
		ON CONFLICT (tenant_id, company_id) DO UPDATE SET account_sid = EXCLUDED.account_sid, auth_token_sealed = EXCLUDED.auth_token_sealed,
			sender = EXCLUDED.sender, per_day = EXCLUDED.per_day, order_texts = EXCLUDED.order_texts, saved_by_id = EXCLUDED.saved_by_id,
			checked_at = CASE WHEN $10 THEN now() ELSE company_text_accounts.checked_at END,
			problem = CASE WHEN $10 THEN '' ELSE company_text_accounts.problem END,
			problem_at = CASE WHEN $10 THEN NULL ELSE company_text_accounts.problem_at END, updated_at = now()`,
		scope.TenantID, scope.CompanyID, c.AccountSID, sealed, c.Sender, c.PerDay, c.OrderTexts, key, scope.UserID, test); err != nil {
		return nil, fmt.Errorf("companytext: keep the text account: %w", err)
	}
	s.audit.Write(ctx, "Company", scope.CompanyID, "text_account_changed", map[string]any{
		"account_sid": c.AccountSID, "sender": c.Sender, "per_day": c.PerDay, "order_texts": c.OrderTexts,
	})
	return s.Get(ctx)
}

func newReplyKey() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("companytext: make the address for replies: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Remove stops the company's texts. The phones that said STOP stay stopped.
func (s *Service) Remove(ctx context.Context) error {
	scope := tenant.FromContext(ctx)
	tag, err := db.Querier(ctx, s.pool).Exec(ctx, `DELETE FROM company_text_accounts WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID)
	if err != nil {
		return fmt.Errorf("companytext: remove the text account: %w", err)
	}
	if tag.RowsAffected() > 0 {
		s.audit.Write(ctx, "Company", scope.CompanyID, "text_account_removed", nil)
	}
	return nil
}
