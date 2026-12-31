package companytext

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	neturl "net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Where a stop came from.
const (
	StopByReply    = "reply"
	StopByProvider = "provider"
)

// numberHash is how the stop list keeps a number, in E.164: the list has to
// outlast the erasure of the person's records, so it holds no number anybody
// can read, only what tells this company's sender that this one said stop.
func numberHash(scope tenant.Scope, phone string) string {
	sum := sha256.Sum256([]byte("text stop\n" + scope.TenantID + "\n" + scope.CompanyID + "\n" + phone))
	return hex.EncodeToString(sum[:])
}

// Stopped reports whether phone, in E.164, told the company in ctx to stop.
func (s *Service) Stopped(ctx context.Context, phone string) (bool, error) {
	scope := tenant.FromContext(ctx)
	var stopped bool
	if err := db.Querier(ctx, s.pool).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM text_stops WHERE tenant_id = $1 AND company_id = $2 AND number_hash = $3)`,
		scope.TenantID, scope.CompanyID, numberHash(scope, phone)).Scan(&stopped); err != nil {
		return false, fmt.Errorf("companytext: read the stop list: %w", err)
	}
	return stopped, nil
}

// Stop keeps phone from getting any more texts of the company in ctx.
func (s *Service) Stop(ctx context.Context, phone, source string) error {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `INSERT INTO text_stops (tenant_id, company_id, number_hash, source) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id, company_id, number_hash) DO NOTHING`, scope.TenantID, scope.CompanyID, numberHash(scope, phone), source); err != nil {
		return fmt.Errorf("companytext: add to the stop list: %w", err)
	}
	return nil
}

// Start lets phone get the company's texts again.
func (s *Service) Start(ctx context.Context, phone string) error {
	scope := tenant.FromContext(ctx)
	if _, err := db.Querier(ctx, s.pool).Exec(ctx, `DELETE FROM text_stops WHERE tenant_id = $1 AND company_id = $2 AND number_hash = $3`,
		scope.TenantID, scope.CompanyID, numberHash(scope, phone)); err != nil {
		return fmt.Errorf("companytext: take off the stop list: %w", err)
	}
	return nil
}

// ErrNotTwilio: a request to the replies address that Twilio did not sign
// with the company's token.
var ErrNotTwilio = errors.New("companytext: the request is not signed by the company's Twilio account")

// AccountOfReplies finds the account behind the key of a replies address, for
// the caller to enter its company's scope. query runs across tenants.
const AccountOfReplies = `SELECT tenant_id::text, company_id, id FROM company_text_accounts WHERE reply_key = $1`

// Reply takes what Twilio posted to the replies address of the company in
// ctx: STOP puts the sender on the stop list, START takes it off, anything
// else is left alone. The request must carry Twilio's signature, made with the
// company's own auth token over the address the company was given.
func (s *Service) Reply(ctx context.Context, form neturl.Values, signature string) (sms.Reply, error) {
	a, err := s.load(ctx)
	if err != nil {
		return sms.ReplyOther, err
	}
	if a == nil || a.ReplyURL == "" {
		return sms.ReplyOther, ErrNotTwilio
	}
	token, err := s.box.Open(a.sealed, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return sms.ReplyOther, fmt.Errorf("companytext: open the auth token: %w", err)
	}
	if !sms.ValidSignature(token, a.ReplyURL, form, signature) || form.Get("AccountSid") != a.AccountSID {
		return sms.ReplyOther, ErrNotTwilio
	}
	from := form.Get("From")
	if !senderNumber.MatchString(from) {
		return sms.ReplyOther, nil
	}
	reply := sms.ReadReply(form.Get("Body"), form.Get("OptOutType"))
	switch reply {
	case sms.ReplyStop:
		err = s.Stop(ctx, from, StopByReply)
	case sms.ReplyStart:
		err = s.Start(ctx, from)
	}
	return reply, err
}

// Refusal says why a text may not leave now. Again is when it may; zero is
// never.
type Refusal struct {
	Reason string
	Again  time.Time
}

func (r *Refusal) Error() string { return r.Reason }

// Take counts one more text of the company in ctx against its perDay (UTC),
// and returns a *Refusal when the day is full. It works outside the caller's
// transaction, so a text that left stays counted.
func (s *Service) Take(ctx context.Context, perDay int) error {
	_, err := s.TakeDay(ctx, perDay)
	return err
}

// TakeDay counts one more text against the current UTC day and returns that
// exact day so GiveBackDay refunds the period that was charged even across midnight.
func (s *Service) TakeDay(ctx context.Context, perDay int) (time.Time, error) {
	scope := tenant.FromContext(ctx)
	day := s.now().UTC().Truncate(24 * time.Hour)
	err := s.count(ctx, `
		INSERT INTO company_text_days AS d (tenant_id, company_id, day, sent) SELECT $1, $2, $3::date, 1 WHERE $4::int >= 1
		ON CONFLICT (tenant_id, company_id, day) DO UPDATE SET sent = d.sent + 1 WHERE d.sent + 1 <= $4::int
		RETURNING sent`, scope.TenantID, scope.CompanyID, day, perDay)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, &Refusal{
			Reason: fmt.Sprintf("The company reached the %d texts it lets itself send in a day. Sending goes on after midnight UTC. To send more, raise the number in Settings, Text messages.", perDay),
			Again:  day.Add(24 * time.Hour),
		}
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("companytext: count the texts of the company: %w", err)
	}
	return day, nil
}

// GiveBack takes back the count of a text that did not leave after all.
func (s *Service) GiveBack(ctx context.Context) {
	s.GiveBackDay(ctx, s.now().UTC().Truncate(24*time.Hour))
}

// GiveBackDay refunds one text from the exact UTC day returned by TakeDay.
func (s *Service) GiveBackDay(ctx context.Context, day time.Time) {
	scope := tenant.FromContext(ctx)
	if day.IsZero() {
		day = s.now()
	}
	day = day.UTC().Truncate(24 * time.Hour)
	if err := s.count(ctx, `UPDATE company_text_days SET sent = GREATEST(sent - 1, 0) WHERE tenant_id = $1 AND company_id = $2 AND day = $3::date RETURNING sent`,
		scope.TenantID, scope.CompanyID, day); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		logging.LogInfraFailure(ctx, "companytext.give_back_failed", "companytext.Service.GiveBack", "update", err)
	}
}

// count runs one statement on the company's count of the day. Senders at the
// same moment wait for each other's row, which the pool's repeatable read
// would refuse.
func (s *Service) count(ctx context.Context, sql string, args ...any) error {
	ctx = db.WithoutTx(ctx)
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var sent int
	if err := tx.QueryRow(ctx, sql, args...).Scan(&sent); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// PurgeDays deletes the counts of days before now less keep, of every company.
// The retention job runs it.
func PurgeDays(ctx context.Context, pool db.Pool, now time.Time, keep time.Duration) error {
	if _, err := pool.Exec(ctx, `DELETE FROM company_text_days WHERE day < $1::date`, now.Add(-keep).UTC()); err != nil {
		return fmt.Errorf("companytext: purge old days: %w", err)
	}
	return nil
}
