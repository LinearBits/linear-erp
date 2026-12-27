//go:build integration

package companytext_test

import (
	"context"
	neturl "net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/twiliofake"
)

var testSID = "AC" + strings.Repeat("a", 32)

const (
	testToken = "0123456789abcdef0123456789abcdef"
)

func TestCompanyTextAccount(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	company := func(name string) context.Context {
		tenantID, companyID := uuid.NewString(), uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "IT Text", name)
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-text"})
	}
	shop, other := company("Nile Repairs"), company("Delta Toys")
	twilio := &twiliofake.Twilio{}
	twilio.RequireToken(testToken)
	cfg := testutil.Config()
	cfg.AppBaseURL = "https://shop.example.com/erp"
	service := companytext.New(cfg, testutil.OpenIntegrationRLSDBPool(t, ctx), audit.NullWriter{}, twilio)
	change := companytext.Change{AccountSID: testSID, AuthToken: "ffffffffffffffffffffffffffffffff", Sender: "+1 555 010 0000", TestTo: "(555) 010-3000"}

	_, err := service.Save(shop, "Nile Repairs", "United States", change)
	require.ErrorContains(t, err, "nothing was saved")
	require.ErrorContains(t, err, "Twilio says: Authenticate")
	account, err := service.Get(shop)
	require.NoError(t, err)
	require.Nil(t, account, "an account that failed the test text is not kept")

	change.AuthToken, change.TestTo = testToken, ""
	_, err = service.Save(shop, "Nile Repairs", "United States", change)
	require.ErrorContains(t, err, "for the test text")
	change.TestTo = "(555) 010-3000"
	account, err = service.Save(shop, "Nile Repairs", "United States", change)
	require.NoError(t, err)
	require.Equal(t, "+15550100000", account.Sender)
	require.Equal(t, companytext.DefaultPerDay, account.PerDay)
	require.True(t, account.TakesReplies)
	require.Contains(t, account.ReplyURL, "https://shop.example.com/api/v1/public/text-replies/")
	require.Len(t, twilio.Texts(), 1)
	require.Equal(t, twiliofake.Text{
		AccountSID: testSID, Token: testToken, To: "+15550103000", From: "+15550100000",
		Body: "Nile Repairs: This is a test. Your text messages are set up.",
	}, twilio.Texts()[0])
	var kept string
	require.NoError(t, admin.QueryRow(ctx, `SELECT auth_token_sealed FROM company_text_accounts WHERE company_id = $1`,
		tenant.FromContext(shop).CompanyID).Scan(&kept))
	require.NotContains(t, kept, testToken)

	on, err := service.On(other)
	require.NoError(t, err)
	require.False(t, on, "another workspace does not see it")
	_, err = service.Own(other)
	require.ErrorIs(t, err, companytext.ErrNoAccount)

	// Changing only what the company chose keeps the token and sends no test.
	replies := account.ReplyURL
	account, err = service.Save(shop, "Nile Repairs", "United States", companytext.Change{AccountSID: testSID, Sender: "+15550100000", PerDay: 2, OrderTexts: true})
	require.NoError(t, err)
	require.Equal(t, 2, account.PerDay)
	require.True(t, account.OrderTexts)
	require.Equal(t, replies, account.ReplyURL, "the address Twilio was given stays")
	require.Len(t, twilio.Texts(), 1)
	sending, err := service.Own(shop)
	require.NoError(t, err)
	require.Equal(t, sms.Account{SID: testSID, Token: testToken, Sender: "+15550100000"}, sending.Account)

	// The stored token never goes to another account.
	_, err = service.Save(shop, "Nile Repairs", "United States", companytext.Change{AccountSID: "AC" + "9999999999999999" + "9999999999999999", Sender: "+15550100000"})
	require.ErrorContains(t, err, "Auth Token of this account")

	// A sender name cannot be answered.
	named, err := service.Save(shop, "Nile Repairs", "United States", companytext.Change{AccountSID: testSID, Sender: "NileRepairs", TestTo: "+15550103000", PerDay: 2})
	require.NoError(t, err)
	require.False(t, named.TakesReplies)

	// What is wrong with the account shows until a text goes through again; a
	// customer's wrong number does not.
	twilio.Refuse("+15550109999", 21211, "The 'To' number is not a valid phone number")
	_, err = service.Send(shop, sending.Account, "+15550109999", "Hello")
	require.Equal(t, sms.ProblemNumber, sms.ProblemOf(err))
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Empty(t, account.Problem)
	twilio.RequireToken("another")
	_, err = service.Send(shop, sending.Account, "+15550103000", "Hello")
	require.Equal(t, sms.ProblemAccount, sms.ProblemOf(err))
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Contains(t, account.Problem, "Twilio refused the company's account")
	twilio.RequireToken(testToken)
	_, err = service.Send(shop, sending.Account, "+15550103000", "Hello")
	require.NoError(t, err)
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Empty(t, account.Problem)

	// The company's own number a day (UTC), counted per company.
	require.NoError(t, service.Take(shop, 2))
	require.NoError(t, service.Take(shop, 2))
	var refusal *companytext.Refusal
	require.ErrorAs(t, service.Take(shop, 2), &refusal)
	require.Contains(t, refusal.Reason, "reached the 2 texts")
	require.True(t, refusal.Again.After(time.Now()))
	require.NoError(t, service.Take(other, 2), "another company has its own count")
	service.GiveBack(shop)
	require.NoError(t, service.Take(shop, 2))
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Equal(t, 2, account.SentToday)

	// A text can leave in the middle of a save, and stays counted without it.
	tx, err := admin.Begin(ctx)
	require.NoError(t, err)
	err = service.Take(db.ContextWithTx(shop, tx), 3)
	require.NoError(t, tx.Rollback(ctx))
	require.NoError(t, err)
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Equal(t, 3, account.SentToday)

	require.NoError(t, service.Remove(shop))
	on, err = service.On(shop)
	require.NoError(t, err)
	require.False(t, on)
}

func TestRepliesStopAndStartTexts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	company := func() context.Context {
		tenantID, companyID := uuid.NewString(), uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "IT Text", "Nile Repairs")
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-text"})
	}
	shop, other := company(), company()
	cfg := testutil.Config()
	cfg.AppBaseURL = "https://shop.example.com"
	service := companytext.New(cfg, testutil.OpenIntegrationRLSDBPool(t, ctx), audit.NullWriter{}, &twiliofake.Twilio{})
	otherToken := "ffffffffffffffffffffffffffffffff"
	account, err := service.Save(shop, "Nile Repairs", "US", companytext.Change{AccountSID: testSID, AuthToken: testToken, Sender: "+15550100000", TestTo: "+15550103000"})
	require.NoError(t, err)
	_, err = service.Save(other, "Delta Toys", "US", companytext.Change{AccountSID: testSID, AuthToken: otherToken, Sender: "+15550100001", TestTo: "+15550103000"})
	require.NoError(t, err)

	reply := func(body string) neturl.Values {
		return neturl.Values{"AccountSid": {testSID}, "From": {"+15550103000"}, "To": {"+15550100000"}, "Body": {body}, "MessageSid": {"SM1"}}
	}
	stopped := func(scope context.Context) bool {
		is, err := service.Stopped(scope, "+15550103000")
		require.NoError(t, err)
		return is
	}

	stop := reply("Stop")
	for name, signature := range map[string]string{
		"no signature":          "",
		"another company's key": sms.Signature(otherToken, account.ReplyURL, stop),
		"another address":       sms.Signature(testToken, account.ReplyURL+"x", stop),
		"another body":          sms.Signature(testToken, account.ReplyURL, reply("hello")),
	} {
		_, err := service.Reply(shop, stop, signature)
		require.ErrorIs(t, err, companytext.ErrNotTwilio, name)
	}
	require.False(t, stopped(shop), "an unsigned STOP changes nothing")

	fromElsewhere := reply("STOP")
	fromElsewhere.Set("AccountSid", "AC"+"9999999999999999"+"9999999999999999")
	_, err = service.Reply(shop, fromElsewhere, sms.Signature(testToken, account.ReplyURL, fromElsewhere))
	require.ErrorIs(t, err, companytext.ErrNotTwilio, "a request about another Twilio account")

	got, err := service.Reply(shop, stop, sms.Signature(testToken, account.ReplyURL, stop))
	require.NoError(t, err)
	require.Equal(t, sms.ReplyStop, got)
	require.True(t, stopped(shop))
	require.False(t, stopped(other), "a STOP to one company does not stop another")
	_, err = service.Reply(shop, stop, sms.Signature(testToken, account.ReplyURL, stop))
	require.NoError(t, err, "Twilio sends some replies twice")
	shown, err := service.Get(shop)
	require.NoError(t, err)
	require.Equal(t, 1, shown.Stopped)

	thanks := reply("thanks, see you then")
	got, err = service.Reply(shop, thanks, sms.Signature(testToken, account.ReplyURL, thanks))
	require.NoError(t, err)
	require.Equal(t, sms.ReplyOther, got)
	require.True(t, stopped(shop))

	start := reply("START")
	got, err = service.Reply(shop, start, sms.Signature(testToken, account.ReplyURL, start))
	require.NoError(t, err)
	require.Equal(t, sms.ReplyStart, got)
	require.False(t, stopped(shop))
}
