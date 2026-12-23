//go:build integration

package workspacedata_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/suiteownership"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// personLooking finds the columns that name a customer or an employee or hold
// how to reach them. A table that has one is declared by its module
// (pluginkit.PersonalTable) or named below with the reason it is not.
var personLooking = regexp.MustCompile(`^(customer_id|employee_id|cashier_id|staff_id|driver_id|invitee_.*|candidate_.*|guest_name|contact_name|contact_phone|contact_email|emergency_contact_.*|full_name|first_name|last_name|date_of_birth|social_security_number|email|.*_email|phone|.*_phone|mobile|whatsapp|to_address|ip_address|client_ip|user_agent|(customer|cashier|employee|user|author|actor|assigned_to|assigned_by|reviewed_by|created_by|performed_by|fired_by|closed_by|driver|recipient|holder)_name)$`)

const (
	copiesOfRows = "redact_erased_person takes the person out of it"
	onlyLinks    = "it points at the person and says nothing about them; the person's own record is erased"
	shortLived   = "it is removed again within days"
	business     = "it is about the business itself or its suppliers"
	hostAccount  = "it belongs to a LinearBits account, which the account owner erases"
)

var notPersonal = map[string]string{
	"audit_logs":                       copiesOfRows,
	"audit_logs_archive":               copiesOfRows,
	"workflow_collaborators":           copiesOfRows,
	"coupon_redemptions":               onlyLinks,
	"sale_promotion_claims":            onlyLinks,
	"customer_balance_split_log":       onlyLinks,
	"intercompany_partners":            onlyLinks,
	"customer_balance_split_review":    onlyLinks,
	"payroll_leave_days":               onlyLinks,
	"payroll_paid_days":                onlyLinks,
	"pos_terminal_configs":             onlyLinks,
	"notification_email_outbox":        shortLived,
	"company_invitations":              shortLived,
	"companies":                        business,
	"warehouses":                       business,
	"vendors":                          business,
	"tenants":                          business,
	"stripe_customers":                 business,
	"calendly_calendar_connections":    hostAccount,
	"calendly_booking_calendar_events": hostAccount,
	"calendly_calendar_links":          hostAccount,
	"privacy_settings":                 "it holds the words that stand where a name was",
}

func declaredTables() map[string][]pluginkit.PersonalTable {
	out := map[string][]pluginkit.PersonalTable{}
	for _, manifest := range pluginkit.All() {
		for _, p := range manifest.PersonalData {
			out[p.Table] = append(out[p.Table], p)
		}
	}
	return out
}

func testPersonalDataIsDeclared(t *testing.T, db *filledDatabase) {
	declared := declaredTables()
	owners, err := suiteownership.Build(pluginkit.All())
	require.NoError(t, err)
	for _, manifest := range pluginkit.All() {
		for _, p := range manifest.PersonalData {
			owner, _ := owners.Suite(p.Table)
			for _, e := range manifest.Entities {
				own, _ := owners.Suite(e.Table)
				require.Equal(t, own, owner, "module %s declares %s, which another suite owns", manifest.ID, p.Table)
			}
		}
	}
	for _, table := range db.tables {
		covered := map[string]bool{}
		for _, p := range declared[table] {
			for _, name := range append(p.PersonalColumns(), p.Internal...) {
				covered[name] = true
			}
		}
		for _, col := range db.columns[table] {
			// A company writes what it likes in the fields it adds to a record.
			own := col.name == customfields.Column && len(declared[table]) > 0
			if !own && !personLooking.MatchString(col.name) {
				continue
			}
			link := strings.HasSuffix(col.name, "_id")
			switch reason := notPersonal[table]; {
			case len(declared[table]) > 0 && (link || covered[col.name]):
			case len(declared[table]) == 0 && reason != "":
			default:
				t.Errorf("%s.%s looks like personal data: declare it in its module's personal_data.go", table, col.name)
			}
		}
	}
	for table, reason := range notPersonal {
		require.NotEmpty(t, reason)
		require.Empty(t, declared[table], "%s is declared and excused", table)
	}
}

var (
	matchedByPerson  = regexp.MustCompile(`t\.([a-z_]+)(?:::text)? = \$2`)
	matchedByAccount = regexp.MustCompile(`t\.([a-z_]+) = ANY \(\$3\)`)
)

// person is one customer or employee of a filled workspace and everything the
// declarations say is theirs: the first row of each table.
type person struct {
	kind        pluginkit.PersonKind
	id, account string
	tables      []pluginkit.PersonalTable
}

func rowID(db *filledDatabase, tenantID, table string, k int) string {
	return fmt.Sprint(db.row(tenantID, table, k)["id"])
}

// givePerson points the first row of every declared table at one person, in the
// states an erasure accepts.
func givePerson(t *testing.T, ctx context.Context, db *filledDatabase, tenantID string, kind pluginkit.PersonKind) person {
	t.Helper()
	p := person{kind: kind, account: rowID(db, tenantID, "users", 0)}
	for _, list := range declaredTables() {
		for _, d := range list {
			if d.Of == kind {
				p.tables = append(p.tables, d)
				if d.Person {
					p.id = rowID(db, tenantID, d.Table, 0)
				}
			}
		}
	}
	require.NotEmpty(t, p.id)
	conn, err := db.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, `SET session_replication_role = replica`)
	require.NoError(t, err)
	defer func() { _, _ = conn.Exec(context.Background(), `RESET session_replication_role`) }()
	set := func(table, assignment string, args ...any) {
		_, err := conn.Exec(ctx, fmt.Sprintf(`UPDATE %s t SET %s WHERE t.tenant_id = $1 AND t.id::text = $2`, pgx.Identifier{table}.Sanitize(), assignment),
			append([]any{tenantID, rowID(db, tenantID, table, 0)}, args...)...)
		require.NoError(t, err, "%s: %s", table, assignment)
	}
	for _, d := range p.tables {
		if d.Person {
			continue
		}
		if d.OfRecords {
			set(d.Table, "entity_type = $3, entity_id = $4", map[pluginkit.PersonKind]string{pluginkit.PersonCustomer: "Customer", pluginkit.PersonEmployee: "Employee"}[kind], p.id)
			continue
		}
		if d.Record != "" {
			set(d.Table, pgx.Identifier{d.RecordColumn}.Sanitize()+" = $3", rowID(db, tenantID, tableOf(d.Record), 0))
			continue
		}
		for _, m := range matchedByPerson.FindAllStringSubmatch(d.Match(), -1) {
			if strings.HasSuffix(m[1], "_target_id") {
				set(d.Table, "entity_type = $3, entity_id = $4", string(kind), p.id) // the target columns follow these
				continue
			}
			set(d.Table, pgx.Identifier{m[1]}.Sanitize()+" = $3", p.id)
		}
		for _, m := range matchedByAccount.FindAllStringSubmatch(d.Match(), -1) {
			set(d.Table, pgx.Identifier{m[1]}.Sanitize()+" = $3", p.account)
		}
	}
	account := rowID(db, tenantID, "users", 0)
	if kind == pluginkit.PersonCustomer {
		set("customers", "anonymized_at = NULL, merged_into_id = NULL, account_balance = 0, store_credit_balance = 0")
		set("parked_orders", "customer = jsonb_build_object('id', $3::text, 'name', 'cart of ' || $3::text)", p.id)
		set("online_orders", "lines = jsonb_build_array(jsonb_build_object('name', 'Soup', 'note', 'no salt for ' || $3::text))", p.id)
		set("comments", "entity_type = 'customer'")
		set("tasks", "linked_entity_type = 'Customer'")
		// The first message of the outbox is about the booking; its id is a counter.
		_, err = conn.Exec(ctx, `UPDATE calendly_booking_outbox SET booking_id = $2::uuid, delivered_at = now()
			WHERE id = (SELECT min(id) FROM calendly_booking_outbox WHERE tenant_id = $1)`, tenantID, rowID(db, tenantID, "appointments", 0))
		require.NoError(t, err)
		_, err = conn.Exec(ctx, `UPDATE users SET customer_id = $2, employee_id = NULL, status = 'deactivated' WHERE id = $1`, account, p.id)
	} else {
		set("employees", "anonymized_at = NULL, employment_status = 'resigned'")
		_, err = conn.Exec(ctx, `UPDATE users SET employee_id = $2, customer_id = NULL, status = 'deactivated' WHERE id = $1`, account, p.id)
	}
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `UPDATE user_roles SET is_active = false WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)
	return p
}

func tableOf(entity string) string {
	for table, name := range workspacedata.EntityNames() {
		if strings.EqualFold(name, entity) {
			return table
		}
	}
	return ""
}

// rowsOf reads every row of a workspace as JSON, by table and id.
func (db *filledDatabase) rowsOf(t *testing.T, ctx context.Context, tenantID string) map[string]map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]map[string]any{}
	for _, table := range db.tables {
		rows, err := db.Query(ctx, fmt.Sprintf(`SELECT to_jsonb(x) FROM %s x WHERE tenant_id = $1`, pgx.Identifier{table}.Sanitize()), tenantID)
		require.NoError(t, err, table)
		list, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
		require.NoError(t, err, table)
		out[table] = map[string]map[string]any{}
		for i, row := range list {
			key := fmt.Sprint(row["id"])
			switch id := row["id"].(type) {
			case nil:
				key = fmt.Sprint(i)
			case float64:
				key = fmt.Sprint(int64(id))
			}
			out[table][key] = row
		}
	}
	return out
}

func testPersonIsErased(t *testing.T, ctx context.Context, db *filledDatabase, kind pluginkit.PersonKind) {
	cfg := workspaceConfig(t)
	root := cfg.FileUploadDir
	shop, neighbour := db.addWorkspace(t, ctx, "privacy-"+string(kind)), db.addWorkspace(t, ctx, "privacy-next-to-"+string(kind))
	p := givePerson(t, ctx, db, shop, kind)
	company := rowID(db, shop, "companies", 0)
	picture := strings.ToLower(shop) + "/" + company + "/picture.png"
	putFile(t, root, picture)
	// A file kept with the person's record, and one kept with the document the
	// law keeps: it goes when the name on the document does.
	scan, issued := storage.PrivateFolder(shop)+company+"/scan", storage.PrivateFolder(shop)+company+"/issued"
	putFile(t, root, scan)
	putFile(t, root, issued)
	personTable, legal := "customers", "invoices"
	if kind == pluginkit.PersonEmployee {
		personTable, legal = "employees", "payslips"
	}
	legalDay := map[string]string{"invoices": "invoice_date", "payslips": "period_end"}[legal]
	legalName := map[string]string{"invoices": "customer_name", "payslips": "employee_name"}[legal]
	for _, sql := range []string{
		`UPDATE ` + personTable + ` SET company_id = $2, photo_url = '/api/v1/public/files/` + picture + `?sig=x' WHERE tenant_id = $1 AND id = '` + p.id + `'`,
		`UPDATE ` + legal + ` SET ` + legalDay + ` = current_date - 30 WHERE tenant_id = $1 AND $2 <> ''`,
		`UPDATE payments SET paid_at = current_date - 30 WHERE tenant_id = $1 AND $2 <> ''`,
		`DELETE FROM privacy_settings WHERE tenant_id = $1 AND $2 <> ''`,
	} {
		_, err := db.Exec(ctx, sql, shop, company)
		require.NoError(t, err)
	}
	for i, file := range []string{scan, issued} {
		entity, id := map[string]string{"customers": "Customer", "employees": "Employee"}[personTable], p.id
		if file == issued {
			entity, id = map[string]string{"invoices": "Invoice", "payslips": "Payslip"}[legal], rowID(db, shop, legal, 0)
		}
		_, err := db.Exec(ctx, `UPDATE record_attachments SET storage_key = $3, entity_type = $4, entity_id = $5, removed_at = NULL, purged_at = NULL
			WHERE tenant_id = $1 AND id = $2`, shop, rowID(db, shop, "record_attachments", i), file, entity, id)
		require.NoError(t, err)
	}
	before := db.rowsOf(t, ctx, shop)
	name, _ := before[personTable][p.id]["full_name"].(string)
	email, _ := before[personTable][p.id]["email"].(string)
	require.NotEmpty(t, name)
	_, err := db.Exec(ctx, `INSERT INTO audit_logs (tenant_id, company_id, entity_type, entity_id, entity_name, action, metadata, changes)
		VALUES ($1, $2, 'Person', $3, $4, 'update', jsonb_build_object('email', $5::text, 'nested', jsonb_build_object('full_name', $4::text)),
		        jsonb_build_array(jsonb_build_object('field', 'full_name', 'old_value', $4::text, 'new_value', $4::text)))`, shop, company, p.id, name, email)
	require.NoError(t, err)
	nextDoor := db.fingerprints(t, ctx, neighbour)

	svc := personaldata.New(cfg, db.Pool, postgres.NewTxManager(db.Pool), nil)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: shop, CompanyID: company, UserID: rowID(db, shop, "users", 1), Role: "owner"})
	strangers := tenant.WithScope(ctx, tenant.Scope{TenantID: neighbour, CompanyID: rowID(db, neighbour, "companies", 0), UserID: rowID(db, neighbour, "users", 1), Role: "owner"})

	_, err = svc.Create(strangers, personaldata.NewRequest{PersonKind: kind, PersonID: p.id, Kind: personaldata.KindErase})
	require.Error(t, err, "another workspace asked for this person")
	request, err := svc.Create(scoped, personaldata.NewRequest{PersonKind: kind, PersonID: p.id, Kind: personaldata.KindErase, Note: "asked by " + email})
	require.NoError(t, err)
	again, err := svc.Create(scoped, personaldata.NewRequest{PersonKind: kind, PersonID: p.id, Kind: personaldata.KindErase})
	require.NoError(t, err)
	require.Equal(t, request.ID, again.ID, "asking twice makes one request")
	_, err = svc.Get(strangers, request.ID)
	require.Error(t, err)
	_, err = svc.Erase(strangers, request.ID, "")
	require.Error(t, err)

	if kind == pluginkit.PersonEmployee {
		schedule := rowID(db, shop, "report_schedules", 0)
		var others []string
		require.NoError(t, db.QueryRow(ctx, `SELECT recipients FROM report_schedules WHERE tenant_id = $1 AND id = $2`, shop, schedule).Scan(&others))
		_, err = db.Exec(ctx, `UPDATE report_schedules t SET recipients = ARRAY['books@example.test', (SELECT upper(email) FROM users WHERE id::text = $2)]
			WHERE t.tenant_id = $1 AND t.id = $3`, shop, p.account, schedule)
		require.NoError(t, err)
		details, err := svc.Get(scoped, request.ID)
		require.NoError(t, err)
		require.Len(t, details.Blockers, 1)
		require.Contains(t, details.Blockers[0], "Reports still emailed to them: 1.")
		_, err = db.Exec(ctx, `UPDATE report_schedules SET recipients = $3 WHERE tenant_id = $1 AND id = $2`, shop, schedule, others)
		require.NoError(t, err)
	}
	details, err := svc.Get(scoped, request.ID)
	require.NoError(t, err)
	require.Empty(t, details.Blockers)
	require.Greater(t, len(details.Held), 8)

	archive := personCopy(t, scoped, svc, kind, p.id)
	require.Contains(t, archive["README.txt"], ".csv")
	require.Subset(t, keys(archive), []string{"files/picture.png", "files/scan", "files/issued"})
	for file, text := range archive {
		require.NotContains(t, text, rowID(db, shop, "users", 1), "%s holds someone else's data", file)
	}
	require.Contains(t, archive["README.txt"]+archive[map[string]string{"customers": "customer-details.csv", "employees": "staff-file.csv"}[personTable]], email)

	done, err := svc.Erase(scoped, request.ID, "")
	require.NoError(t, err)
	require.Equal(t, "completed", done.Status)
	require.NotNil(t, done.NamesKeptUntil, "a document of last month keeps its name")
	_, err = svc.Erase(scoped, request.ID, "")
	require.Error(t, err, "a second approval")
	require.NoFileExists(t, filepath.Join(root, picture))
	require.NoFileExists(t, filepath.Join(root, scan))
	require.FileExists(t, filepath.Join(root, issued), "the document the law keeps")

	after := db.rowsOf(t, ctx, shop)
	require.Equal(t, name, before[personTable][p.id]["full_name"])
	require.Equal(t, before[legal][rowID(db, shop, legal, 0)][legalName], after[legal][rowID(db, shop, legal, 0)][legalName], "the law keeps this name for now")
	_, err = db.Exec(ctx, `UPDATE `+legal+` SET `+legalDay+` = current_date - interval '8 years' WHERE tenant_id = $1`, shop)
	require.NoError(t, err)
	alsoKept := map[string]string{"payments": "paid_at", "einvoice_documents": "document_date"}
	for table, day := range alsoKept {
		_, err = db.Exec(ctx, `UPDATE `+table+` SET `+day+` = current_date - interval '8 years' WHERE tenant_id = $1`, shop)
		require.NoError(t, err)
	}
	_, err = db.Exec(ctx, `UPDATE privacy_requests SET finish_on = current_date WHERE id = $1`, request.ID)
	require.NoError(t, err)
	svc.RunDue(ctx)
	var left bool
	require.NoError(t, db.QueryRow(ctx, `SELECT finish_on IS NOT NULL FROM privacy_requests WHERE id = $1`, request.ID).Scan(&left))
	require.False(t, left, "something is left to do")
	require.NoFileExists(t, filepath.Join(root, issued))
	after = db.rowsOf(t, ctx, shop)

	personal := map[string]map[string]bool{}
	var values []string
	for _, d := range p.tables {
		if personal[d.Table] == nil {
			personal[d.Table] = map[string]bool{"raw_payload": true, "updated_at": true}
		}
		id := rowID(db, shop, d.Table, 0)
		if d.Table == "calendly_booking_outbox" {
			id = slices.Min(slices.Collect(maps.Keys(before[d.Table])))
		}
		was, is := before[d.Table][id], after[d.Table][id]
		require.NotNil(t, was, d.Table)
		require.NotNil(t, is, "%s: the record itself is gone", d.Table)
		for _, column := range d.PersonalColumns() {
			personal[d.Table][column] = true
			_, assigned := d.Set[column]
			// These say which account it was, and the account is erased itself.
			if assigned || column == "user_id" || column == "profile_id" || column == "pad_profile_id" {
				continue
			}
			if text, ok := was[column].(string); ok && len(text) >= 32 {
				values = append(values, text)
				require.NotEqual(t, text, is[column], "%s.%s is still there", d.Table, column)
			}
		}
	}
	require.Greater(t, len(values), 20)
	for table, rows := range after {
		for id, row := range rows {
			raw, err := json.Marshal(row)
			require.NoError(t, err)
			for _, value := range values {
				require.NotContains(t, string(raw), value, "%s %s still holds a personal value", table, id)
			}
		}
	}
	moved := map[string]bool{"audit_logs": true, "privacy_requests": true, "entity_revisions": true, "event_outbox": true, "event_outbox_dead": true,
		"webhook_logs": true, "webhook_delivery_queue": true, "workflow_collaborators": true, "notifications": true}
	for table, rows := range before {
		if moved[table] {
			continue
		}
		require.Len(t, after[table], len(rows), table)
		for id, was := range rows {
			is := after[table][id]
			changed := []string{}
			for column := range was {
				if a, _ := json.Marshal(was[column]); !bytes.Equal(a, must(json.Marshal(is[column]))) {
					changed = append(changed, column)
				}
			}
			slices.Sort(changed)
			for _, column := range changed {
				if table == legal && column == legalDay || alsoKept[table] == column {
					continue
				}
				require.True(t, personal[table][column] && (id != rowID(db, shop, table, 1) || table == "record_attachments"), "%s.%s of %s changed, and it is not the person's data", table, column, id)
			}
		}
	}
	require.Equal(t, nextDoor, db.fingerprints(t, ctx, neighbour), "the workspace next door changed")
	_, err = svc.Create(scoped, personaldata.NewRequest{PersonKind: kind, PersonID: p.id, Kind: personaldata.KindExport})
	require.Error(t, err, "a copy of an erased person")
}

func must(raw []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return raw
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func personCopy(t *testing.T, ctx context.Context, svc *personaldata.Service, kind pluginkit.PersonKind, id string) map[string]string {
	t.Helper()
	request, err := svc.Create(ctx, personaldata.NewRequest{PersonKind: kind, PersonID: id, Kind: personaldata.KindExport})
	require.NoError(t, err)
	_, _, err = svc.CopyLink(ctx, request.ID, func(context.Context, string, []string) bool { return false })
	require.ErrorContains(t, err, "your role does not show you everything")
	_, until, err := svc.CopyLink(ctx, request.ID, func(context.Context, string, []string) bool { return true })
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(15*time.Minute), until, time.Minute)
	var buf bytes.Buffer
	require.NoError(t, svc.WriteCopy(ctx, request, &buf))
	archive, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)
	out := map[string]string{}
	for _, f := range archive.File {
		in, err := f.Open()
		require.NoError(t, err)
		raw, err := io.ReadAll(in)
		require.NoError(t, err)
		require.NoError(t, in.Close())
		out[f.Name] = string(raw)
	}
	if dir := os.Getenv("KEEP_PRIVACY_COPY"); dir != "" {
		require.NoError(t, os.WriteFile(filepath.Join(dir, string(kind)+".zip"), buf.Bytes(), 0o600))
	}
	return out
}

func TestPersonalData_InEveryTable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db := newFilledDatabase(t, ctx)
	// Triggers that check one record against another refuse made-up rows. They are
	// covered by TestPrivacyRequest in erp, on records the application wrote.
	for _, table := range db.tables {
		_, err := db.Exec(ctx, `ALTER TABLE `+pgx.Identifier{table}.Sanitize()+` DISABLE TRIGGER USER`)
		require.NoError(t, err)
	}
	t.Run("every table that names a person is declared", func(t *testing.T) { testPersonalDataIsDeclared(t, db) })
	for _, kind := range personaldata.Kinds {
		t.Run("an erased "+string(kind)+" is gone from every table", func(t *testing.T) { testPersonIsErased(t, ctx, db, kind) })
	}
}
