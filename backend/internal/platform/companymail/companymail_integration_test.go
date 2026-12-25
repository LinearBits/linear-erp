//go:build integration

package companymail_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/companymail"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/mailbox"
)

func TestCompanyMailServer(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	company := func(name string) context.Context {
		tenantID, companyID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "IT Mail", name)
		_, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, full_name, password_hash, status)
			VALUES ($1, $2, $3, 'Owner', 'x', 'active')`, userID, tenantID, userID[:8]+"@owner.example.com")
		require.NoError(t, err)
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID})
	}
	shop, other := company("Nile Repairs"), company("Delta Toys")
	service := companymail.New(testutil.Config(), testutil.OpenIntegrationRLSDBPool(t, ctx), audit.NullWriter{})
	mail := email.NewService(email.NewDeliverer(email.Config{})).WithOwnServers(service)
	server := mailbox.Serve(t, "first")
	change := companymail.Change{Host: "127.0.0.1", Port: server.Port, Username: "shop", Password: "wrong", From: "hello@nile.example.com"}

	_, err := service.Save(shop, "Nile Repairs", change)
	require.ErrorContains(t, err, "did not accept the user name and password")
	account, err := service.Get(shop)
	require.NoError(t, err)
	require.Nil(t, account, "a server that refused the test is not kept")

	change.Password = "first"
	account, err = service.Save(shop, "Nile Repairs", change)
	require.NoError(t, err)
	require.Equal(t, companymail.DefaultCampaignPerDay, account.CampaignPerDay)
	require.Len(t, server.Received(), 1)
	require.Contains(t, server.Received()[0].Data, `From: "Nile Repairs" <hello@nile.example.com>`)
	var kept string
	require.NoError(t, admin.QueryRow(ctx, `SELECT password_sealed FROM company_mail_accounts WHERE company_id = $1`,
		tenant.FromContext(shop).CompanyID).Scan(&kept))
	require.NotContains(t, kept, "first")

	invoice := email.Message{To: []string{"amal@example.com"}, FromName: "Nile Repairs", Subject: "Invoice 7", HTML: "<p>7</p>"}
	require.NoError(t, mail.SendAsCompany(shop, invoice))
	require.Len(t, server.Received(), 2)
	account, err = service.Get(other)
	require.NoError(t, err)
	require.Nil(t, account, "another workspace does not see it")
	_, err = mail.SendMessage(other, invoice)
	require.ErrorIs(t, err, email.ErrNotConfigured)

	// What goes wrong shows on the account until a mail goes through again; a
	// customer's wrong address does not.
	server.Refuse("gone@example.com")
	gone := invoice
	gone.To = []string{"gone@example.com"}
	require.True(t, email.IsPermanent(mail.SendAsCompany(shop, gone)))
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Empty(t, account.Problem)
	server.SetPassword("second")
	require.Error(t, mail.SendAsCompany(shop, invoice))
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Contains(t, account.Problem, "user name and password")
	server.SetPassword("first")
	require.NoError(t, mail.SendAsCompany(shop, invoice))
	account, err = service.Get(shop)
	require.NoError(t, err)
	require.Empty(t, account.Problem)

	// The stored password goes to no other server, and an unchanged one need
	// not be typed again.
	elsewhere := mailbox.Serve(t, "first")
	change.Password = ""
	moved := change
	moved.Port = elsewhere.Port
	_, err = service.Save(shop, "Nile Repairs", moved)
	require.ErrorContains(t, err, "enter the password again")
	require.Empty(t, elsewhere.Received())
	change.From, change.CampaignPerDay = "offers@nile.example.com", 50
	account, err = service.Save(shop, "Nile Repairs", change)
	require.NoError(t, err)
	require.Equal(t, "offers@nile.example.com", account.From)
	require.Equal(t, 50, account.CampaignPerDay)

	require.NoError(t, service.Remove(shop))
	require.ErrorIs(t, mail.SendAsCompany(shop, invoice), email.ErrNotConfigured)

	t.Setenv("ALLOW_PRIVATE_IPS", "")
	for field, bad := range map[string]companymail.Change{
		"mail server's name": {Host: "127.0.0.1", Port: 587, From: "a@b.example"},
		"port":               {Host: "smtp.example.com", Port: 25, From: "a@b.example"},
		"email address":      {Host: "smtp.example.com", Port: 587, From: "Nile <a@b.example>"},
	} {
		_, err := service.Save(shop, "Nile Repairs", bad)
		require.ErrorContains(t, err, field)
	}
	_, err = service.Save(shop, "Nile Repairs", companymail.Change{Host: "localhost.localdomain.invalid", Port: 587, From: "a@b.example"})
	require.Error(t, err)
	require.False(t, strings.Contains(err.Error(), "lookup"), "the answer is in plain words: %v", err)
}
