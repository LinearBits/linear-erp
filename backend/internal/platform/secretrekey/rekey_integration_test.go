//go:build integration

package secretrekey

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/suiteownership"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

var (
	oldKey     = bytes.Repeat([]byte{1}, 32)
	newKey     = bytes.Repeat([]byte{2}, 32)
	unknownKey = bytes.Repeat([]byte{3}, 32)
)

// shop is a workspace with every kind of stored secret, sealed as the modules
// seal them.
type shop struct {
	tenant, company, user string
}

// shopStaff is the till staff of the shops seedShop makes. The database may hold
// PINs of other tests under keys that are gone, and looking for one of those
// tries every PIN there is.
type shopStaff struct{ identity.PINRekeyStore }

func (s shopStaff) PINWorkspaces(ctx context.Context) ([]string, error) {
	all, err := s.PINRekeyStore.PINWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.Conn.Query(ctx, `SELECT id::text FROM tenants WHERE id = ANY ($1::uuid[]) AND name LIKE 'Rekey %' ORDER BY 1`, all)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func seedShop(ctx context.Context, t *testing.T, pool *pgxpool.Pool, key []byte, mode string) shop {
	t.Helper()
	s := shop{tenant: uuid.NewString(), company: uuid.NewString(), user: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, s.tenant, s.company, "Rekey "+mode, "Rekey "+mode)
	t.Cleanup(func() {
		for _, table := range []string{
			"employees", "workflow_executions", "workflows", "workflow_secrets", "webhook_delivery_queue", "webhooks",
			"user_preferences", "company_mail_accounts", "online_payment_accounts", "company_text_accounts", "online_orders", "tenant_oidc_secrets", "workspace_members", "companies",
		} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, s.tenant)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, s.tenant)
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	seal := func(purpose, scope, plain string) string {
		t.Helper()
		sealed, err := secretbox.New(key, purpose).Seal(plain, scope)
		require.NoError(t, err)
		return sealed
	}
	exec(`INSERT INTO tenant_oidc_secrets (tenant_id, oidc_client_secret_enc) VALUES ($1, $2)`, s.tenant, seal("workspace-secrets", s.tenant, "oidc"))
	exec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'x')`, s.user, s.tenant, s.user+"@example.test")
	exec(`INSERT INTO user_preferences (tenant_id, user_id, security_settings) VALUES ($1, $2, jsonb_build_object('two_factor_enabled', true, 'totp_secret', $3::text, 'totp_secret_pending', $4::text, 'totp_last_step', 7))`,
		s.tenant, s.user, seal("mfa-secrets", s.user, "seed"), seal("mfa-secrets", s.user, "pending"))
	exec(`INSERT INTO company_mail_accounts (id, tenant_id, company_id, host, port, username, password_sealed, from_address) VALUES ($1, $2, $3, 'mail.example.test', 587, 'shop', $4, 'shop@example.test')`,
		"cm-"+s.user, s.tenant, s.company, seal("company-mail", s.company, "mail"))
	exec(`INSERT INTO online_payment_accounts (id, tenant_id, company_id, provider, secret_key_sealed, webhook_secret_sealed, webhook_key) VALUES ($1, $2, $3, 'stripe', $4, $5, $1)`,
		"op-"+s.user, s.tenant, s.company, seal("online-payments", s.company, "pay key"), seal("online-payments", s.company, "pay signing"))
	exec(`INSERT INTO company_text_accounts (id, tenant_id, company_id, account_sid, auth_token_sealed, sender, reply_key) VALUES ($1, $2, $3, $5, $4, '+15550100000', $1)`,
		"ct-"+s.user, s.tenant, s.company, seal("company-text", s.company, "text"), "AC"+strings.Repeat("a", 32))
	exec(`INSERT INTO online_orders (id, tenant_id, company_id, order_number, secret_hash, request_hash, order_type, lines, link_token_sealed)
		VALUES ($1, $2, $3, 'WEB-1', encode(sha256(('s' || $1)::bytea), 'hex'), encode(sha256(('r' || $1)::bytea), 'hex'), 'takeaway', '[]', $4)`,
		"oo-"+s.user, s.tenant, s.company, seal("online-order-links", s.company, "link"))
	exec(`INSERT INTO webhooks (id, tenant_id, company_id, url, secret, events) VALUES ($1, $2, $3, 'https://example.test', $4, '["*"]')`,
		"wh-"+s.user, s.tenant, s.company, seal("webhook-secrets", "", "hook"))
	exec(`INSERT INTO webhook_delivery_queue (id, webhook_id, tenant_id, company_id, event, url, secret, payload) VALUES ($1, $2, $3, $4, 'sale.created', 'https://example.test', $5, '{}')`,
		"wq-"+s.user, "wh-"+s.user, s.tenant, s.company, seal("webhook-secrets", "", "hook"))
	exec(`INSERT INTO workflow_secrets (id, tenant_id, company_id, name, encrypted_value) VALUES ($1, $2, $3, 'api', $4)`,
		"ws-"+s.user, s.tenant, s.company, seal("workflow-secrets", s.company, "credential"))
	exec(`INSERT INTO workflows (id, tenant_id, company_id, name, created_by) VALUES ($1, $2, $3, 'Rekey', $4)`, "wd-"+s.user, s.tenant, s.company, s.user)
	exec(`INSERT INTO workflow_executions (id, tenant_id, company_id, workflow_id, status, input_params) VALUES ($1, $2, $3, $4, 'finished', jsonb_build_object('triggerKind', 'webhook', 'trigger', $5::text))`,
		"we-"+s.user, s.tenant, s.company, "wd-"+s.user, seal("workflow-secrets", s.company, `{"a":1}`))
	exec(`INSERT INTO workflow_run_waits (execution_id, tenant_id, company_id, node_id, resume_at, sealed_outputs) VALUES ($1, $2, $3, 'n1', now() + interval '1 day', $4)`,
		"we-"+s.user, s.tenant, s.company, seal("workflow-secrets", s.company, `{"n0":2}`))
	return s
}

func (s shop) hire(ctx context.Context, t *testing.T, pool *pgxpool.Pool, key []byte, pin string) string {
	t.Helper()
	id := uuid.NewString()
	fp := platformidentity.PINFingerprint(secretbox.DeriveKey(key, platformidentity.PINFingerprintPurpose), s.tenant, pin)
	_, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, pos_role, pos_pin_fingerprint) VALUES ($1, $2, $3, 'Till', 'Person', 'cashier', $4)`,
		id, s.tenant, s.company, fp)
	require.NoError(t, err)
	return id
}

// opens reads every secret of the shop with key alone.
func (s shop) opens(ctx context.Context, t *testing.T, pool *pgxpool.Pool, key []byte) {
	t.Helper()
	for want, q := range map[string]struct{ purpose, scope, sql, arg string }{
		"oidc":        {"workspace-secrets", s.tenant, `SELECT oidc_client_secret_enc FROM tenant_oidc_secrets WHERE tenant_id = $1::uuid`, s.tenant},
		"seed":        {"mfa-secrets", s.user, `SELECT security_settings->>'totp_secret' FROM user_preferences WHERE user_id = $1`, s.user},
		"pending":     {"mfa-secrets", s.user, `SELECT security_settings->>'totp_secret_pending' FROM user_preferences WHERE user_id = $1`, s.user},
		"mail":        {"company-mail", s.company, `SELECT password_sealed FROM company_mail_accounts WHERE id = 'cm-' || $1`, s.user},
		"pay key":     {"online-payments", s.company, `SELECT secret_key_sealed FROM online_payment_accounts WHERE id = 'op-' || $1`, s.user},
		"pay signing": {"online-payments", s.company, `SELECT webhook_secret_sealed FROM online_payment_accounts WHERE id = 'op-' || $1`, s.user},
		"text":        {"company-text", s.company, `SELECT auth_token_sealed FROM company_text_accounts WHERE id = 'ct-' || $1`, s.user},
		"link":        {"online-order-links", s.company, `SELECT link_token_sealed FROM online_orders WHERE id = 'oo-' || $1`, s.user},
		"hook":        {"webhook-secrets", "", `SELECT secret FROM webhooks WHERE id = 'wh-' || $1`, s.user},
		"credential":  {"workflow-secrets", s.company, `SELECT encrypted_value FROM workflow_secrets WHERE id = 'ws-' || $1`, s.user},
		`{"a":1}`:     {"workflow-secrets", s.company, `SELECT input_params->>'trigger' FROM workflow_executions WHERE id = 'we-' || $1`, s.user},
		`{"n0":2}`:    {"workflow-secrets", s.company, `SELECT sealed_outputs FROM workflow_run_waits WHERE execution_id = 'we-' || $1`, s.user},
	} {
		var sealed string
		require.NoError(t, pool.QueryRow(ctx, q.sql, q.arg).Scan(&sealed))
		plain, err := secretbox.New(key, q.purpose).Open(sealed, q.scope)
		require.NoError(t, err, q.purpose)
		require.Equal(t, want, plain)
	}
	var queued string
	require.NoError(t, pool.QueryRow(ctx, `SELECT secret FROM webhook_delivery_queue WHERE id = 'wq-' || $1`, s.user).Scan(&queued))
	_, err := secretbox.New(key, "webhook-secrets").Open(queued, "")
	require.NoError(t, err)
}

func (s shop) fingerprint(ctx context.Context, t *testing.T, pool *pgxpool.Pool, employee string) string {
	t.Helper()
	var fp string
	require.NoError(t, pool.QueryRow(ctx, `SELECT pos_pin_fingerprint FROM employees WHERE id = $1`, employee).Scan(&fp))
	return fp
}

func connect(ctx context.Context, t *testing.T) *pgx.Conn {
	t.Helper()
	conn, err := Connect(ctx, testutil.IntegrationDatabaseURL())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

func byTarget(summaries []Summary) map[string]Summary {
	out := map[string]Summary{}
	for _, s := range summaries {
		out[s.Target] = s
	}
	return out
}

func TestRekeyMovesEverySecretToTheNewKeyOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	conn := connect(ctx, t)
	_, err := Connect(ctx, testutil.IntegrationDatabaseURL())
	require.ErrorContains(t, err, "another run is active")
	opts := Options{Current: newKey, Previous: [][]byte{oldKey}, TillStaff: shopStaff{identity.PINRekeyStore{Conn: conn}}, BatchSize: 1}
	was, err := Run(ctx, conn, opts)
	require.NoError(t, err)

	before, fresh := seedShop(ctx, t, pool, oldKey, "before"), seedShop(ctx, t, pool, newKey, "after")
	fpUnder := func(key []byte, s shop, pin string) string {
		return platformidentity.PINFingerprint(secretbox.DeriveKey(key, platformidentity.PINFingerprintPurpose), s.tenant, pin)
	}
	cashier, manager := before.hire(ctx, t, pool, oldKey, "0042"), before.hire(ctx, t, pool, oldKey, "731955")
	newcomer := fresh.hire(ctx, t, pool, newKey, "4821")

	dry, err := Run(ctx, conn, opts)
	require.NoError(t, err)
	require.Len(t, dry, len(targets)+1)
	others := byTarget(was)
	for name, s := range byTarget(dry) {
		want := others[name]
		want.Checked, want.Resealed, want.Current = want.Checked+2, want.Resealed+1, want.Current+1
		if name == pinTarget {
			want.Checked, want.Resealed = want.Checked+1, want.Resealed+1
		}
		require.Equal(t, want, s)
	}
	before.opens(ctx, t, pool, oldKey)
	require.Equal(t, fpUnder(oldKey, before, "0042"), before.fingerprint(ctx, t, pool, cashier), "a dry run changes nothing")

	opts.Apply = true
	applied, err := Run(ctx, conn, opts)
	require.NoError(t, err)
	require.Equal(t, dry, applied, "the dry run says what the run does")
	before.opens(ctx, t, pool, newKey)
	fresh.opens(ctx, t, pool, newKey)
	require.Equal(t, fpUnder(newKey, before, "0042"), before.fingerprint(ctx, t, pool, cashier))
	require.Equal(t, fpUnder(newKey, before, "731955"), before.fingerprint(ctx, t, pool, manager))
	require.Equal(t, fpUnder(newKey, fresh, "4821"), fresh.fingerprint(ctx, t, pool, newcomer))
	var step int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (security_settings->>'totp_last_step')::int FROM user_preferences WHERE user_id = $1`, before.user).Scan(&step))
	require.Equal(t, 7, step, "the rest of the settings stays")

	again, err := Run(ctx, conn, opts)
	require.NoError(t, err)
	for _, s := range again {
		require.Zero(t, s.Resealed, s.Target)
	}
}

func TestRekeyGoesOnAfterItWasStopped(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	first, second := seedShop(ctx, t, pool, oldKey, "one"), seedShop(ctx, t, pool, oldKey, "two")

	conn := connect(ctx, t)
	stopped, stop := context.WithCancel(ctx)
	opts := Options{Current: newKey, Previous: [][]byte{unknownKey, oldKey}, TillStaff: shopStaff{identity.PINRekeyStore{Conn: conn}}, Apply: true, BatchSize: 1}
	opts.Progress = func(s Summary) {
		if s.Target == "webhooks.secret" {
			stop()
		}
	}
	_, err := Run(stopped, conn, opts)
	require.ErrorIs(t, err, context.Canceled)
	// A cancelled statement ends the connection, and with it the lock.
	_ = conn.Close(ctx)

	opts.Progress = nil
	conn = connect(ctx, t)
	opts.TillStaff = shopStaff{identity.PINRekeyStore{Conn: conn}}
	summaries, err := Run(ctx, conn, opts)
	require.NoError(t, err)
	done := byTarget(summaries)
	require.Zero(t, done["webhooks.secret"].Resealed, "done before the stop")
	require.EqualValues(t, 2, done["workflow_secrets.encrypted_value"].Resealed)
	first.opens(ctx, t, pool, newKey)
	second.opens(ctx, t, pool, newKey)
}

// One value nobody can open must not keep the others under the old key.
func TestRekeyLeavesWhatItCannotOpen(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	lost, s := seedShop(ctx, t, pool, unknownKey, "lost"), seedShop(ctx, t, pool, oldKey, "kept")
	// Two colleagues with one PIN, one of them under the new key already.
	clash, _ := s.hire(ctx, t, pool, oldKey, "1234"), s.hire(ctx, t, pool, newKey, "1234")

	held := s.fingerprint(ctx, t, pool, clash)

	conn := connect(ctx, t)
	summaries, err := Run(ctx, conn, Options{Current: newKey, Previous: [][]byte{oldKey}, TillStaff: shopStaff{identity.PINRekeyStore{Conn: conn}}, Apply: true, BatchSize: 100})
	require.NoError(t, err)
	done := byTarget(summaries)
	for _, target := range targets {
		require.Positive(t, done[target.name()].Unreadable, target.name())
		require.Positive(t, done[target.name()].Resealed, target.name())
	}
	require.Positive(t, done[pinTarget].Unreadable)
	require.Equal(t, held, s.fingerprint(ctx, t, pool, clash))
	lost.opens(ctx, t, pool, unknownKey)
	s.opens(ctx, t, pool, newKey)
}

func TestRekeyRefusesARoleThatSeesNoRows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	role := "rekey_app_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	_, err := pool.Exec(ctx, fmt.Sprintf(`CREATE ROLE %[1]s LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '%[1]s'`, role))
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DROP ROLE `+role) })
	config, err := pgx.ParseConfig(testutil.IntegrationDatabaseURL())
	require.NoError(t, err)
	_, err = Connect(ctx, fmt.Sprintf("postgres://%[1]s:%[1]s@%[2]s:%[3]d/%[4]s?sslmode=disable", role, config.Host, config.Port, config.Database))
	require.ErrorContains(t, err, "RLS_BYPASS_DATABASE_URL")
}

// A new column for a sealed value has to be in targets, or rotating the key
// loses it.
func TestEveryColumnForASealedValueIsATarget(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	known := map[string]string{
		"workflow_bots.encrypted_token":                 "no code writes it",
		"workflow_bots.encrypted_metadata":              "no code writes it",
		"workflow_integrations.encrypted_token":         "no code writes it",
		"workflow_integrations.encrypted_refresh_token": "no code writes it",
		"system_settings.is_encrypted":                  "a yes or no",
		"online_orders.secret_hash":                     "a one-way hash of the guest's link",
		"ws_tickets.sealed":                             "sealed with the ticket itself, for under a minute",
	}
	for _, target := range targets {
		known[target.table+"."+target.column] = "a target"
	}
	// Filter by suite ownership across the `erp` schema.
	owners, err := suiteownership.Build(pluginkit.All())
	require.NoError(t, err)
	rows, err := pool.Query(ctx, `SELECT table_name || '.' || column_name FROM information_schema.columns
		WHERE table_schema = ANY ($1) AND table_name = ANY ($2)
		  AND column_name ~ '(secret|encrypt|cipher|sealed|_enc$)' ORDER BY 1`, append(suites.Schemas(), "public"), slices.Collect(maps.Keys(owners)))
	require.NoError(t, err)
	columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.NotEmpty(t, columns)
	for _, column := range columns {
		if known[column] == "" {
			t.Errorf("%s looks like it holds a secret: add it to targets, or say here why it does not", column)
		}
	}
}
