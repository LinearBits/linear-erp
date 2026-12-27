package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// SeedStep describes a single seeding step: a JSON file mapped to a DB table.
type SeedStep struct {
	Name      string
	FileName  string
	TableName string
}

// SeedSteps returns seed files in FK-safe order for the given profile.
// Development includes demo/company data and plugin stubs. Other profiles
// get every step and, of the stubs, only the published logic revisions their
// decision tables name: their own files hold the platform catalog only, and
// the shared tenant bundles they load are inserted, never updated.
func SeedSteps(profile string) []SeedStep {
	if strings.TrimSpace(profile) == "" {
		profile = DefaultSeedProfile
	}
	root, err := AutoDetectSeedDataDir(profile)
	if err != nil {
		return nil
	}
	steps, err := seedStepsFromRoot(root, profile)
	if err != nil {
		return nil
	}
	return steps
}

func seedStepsFromRoot(root, profile string) ([]SeedStep, error) {
	if strings.TrimSpace(profile) == "" {
		profile = DefaultSeedProfile
	}
	steps := allSeedSteps()
	stubs, err := buildStubSeedSteps(root, profile)
	if err != nil {
		return nil, err
	}
	demo := isDemoSeedProfile(profile)
	ordered := make([]SeedStep, 0, len(steps)+len(stubs))
	var revisions *SeedStep
	for i := range stubs {
		if stubs[i].Name == "code_revisions" {
			revisions = &stubs[i]
			break
		}
	}
	for _, step := range steps {
		ordered = append(ordered, step)
		if step.Name == "employees" && revisions != nil {
			ordered = append(ordered, *revisions)
		}
	}
	for _, step := range stubs {
		if demo && step.Name != "code_revisions" {
			ordered = append(ordered, step)
		}
	}
	return ordered, nil
}

func allSeedSteps() []SeedStep {
	return []SeedStep{
		{"modules", "modules.json", "modules"},
		{"tenants", "tenant/tenants.json", "tenants"},
		{"subscription_plans", "tenant/subscription_plans.json", "subscription_plans"},
		{"companies", "tenant/companies.json", "companies"},
		{"roles", "auth/roles.json", "roles"},
		{"tenant_modules", "tenant/tenant_modules.json", "tenant_modules"},
		{"warehouses", "inventory/warehouses.json", "warehouses"},
		{"registers", "pos/registers.json", "registers"},
		{"departments", "hr/departments.json", "departments"},
		{"currencies", "currencies.json", "currencies"},
		{"categories", "catalog/categories.json", "categories"},
		{"brands", "catalog/brands.json", "brands"},
		{"vendors", "inventory/vendors.json", "vendors"},
		{"unit_of_measures", "unit_of_measures.json", "unit_of_measures"},
		{"tax_zones", "tax/tax_zones.json", "tax_zones"},
		{"tax_rules", "tax/tax_rules.json", "tax_rules"},
		{"product_attributes", "catalog/product_attributes.json", "product_attributes"},
		{"receipt_templates", "pos/receipt_templates.json", "receipt_templates"},
		{"cash_transaction_reasons", "cash_transaction_reasons.json", "cash_transaction_reasons"},
		{"tenant_logic_templates", "tenant/tenant_logic_templates.json", "tenant_logic_templates"},
		{"system_settings", "tenant/system_settings.json", "system_settings"},
		{"role_templates", "role_templates.json", "role_templates"},
		{"task_templates", "task_templates.json", "task_templates"},
		{"products", "catalog/products.json", "products"},
		{"product_variants", "catalog/product_variants.json", "product_variants"},
		{"stock_levels", "inventory/stock_levels.json", "stock_levels"},
		{"price_lists", "catalog/price_lists.json", "price_lists"},
		{"customers", "crm/customers.json", "customers"},
		{"customer_segments", "crm/customer_segments.json", "customer_segments"},
		{"loyalty_programs", "crm/loyalty_programs.json", "loyalty_programs"},
		{"employees", "hr/employees.json", "employees"},
		{"promotions", "catalog/promotions.json", "promotions"},
		{"gift_cards", "crm/gift_cards.json", "gift_cards"},
		{"pos_terminal_configs", "pos/pos_terminal_configs.json", "pos_terminal_configs"},
		{"packages", "catalog/packages.json", "packages"},
		{"chart_of_accounts", "finance/chart_of_accounts.json", "chart_of_accounts"},
		{"posting_accounts", "finance/posting_accounts.json", "posting_accounts"},
		{"fiscal_periods", "finance/fiscal_periods.json", "fiscal_periods"},
		{"company_settings", "tenant/company_settings.json", "company_settings"},
		{"cashier_sessions", "pos/cashier_sessions.json", "cashier_sessions"},
		{"sales", "pos/sales.json", "sales"},
		{"sale_items", "pos/sale_items.json", "sale_items"},
		{"sales_orders", "pos/sales_orders.json", "sales_orders"},
		{"purchase_orders", "inventory/purchase_orders.json", "purchase_orders"},
		{"purchase_order_items", "inventory/purchase_order_items.json", "purchase_order_items"},
		{"goods_receipts", "inventory/goods_receipts.json", "goods_receipts"},
		{"invoices", "finance/invoices.json", "invoices"},
		{"returns", "pos/returns.json", "returns"},
		{"payments", "pos/payments.json", "payments"},
		{"cash_movements", "pos/cash_movements.json", "cash_movements"},
		{"cashier_ledgers", "pos/cashier_ledgers.json", "cashier_ledgers"},
		{"stock_movements", "inventory/stock_movements.json", "stock_movements"},
		{"customer_transactions", "pos/customer_transactions.json", "customer_transactions"},
		// journals must be seeded before transaction_ledgers because transaction_ledgers.journal_id references journals.id
		{"journals", "finance/journals.json", "journals"},
		{"transaction_ledgers", "finance/transaction_ledgers.json", "transaction_ledgers"},
		{"receipts", "pos/receipts.json", "receipts"},
		{"price_histories", "catalog/price_histories.json", "price_histories"},
		{"documents", "ops/documents.json", "documents"},
		{"document_versions", "ops/document_versions.json", "document_versions"},
		{"tasks", "ops/tasks.json", "tasks"},
		{"approval_workflows", "ops/approval_workflows.json", "approval_workflows"},
		{"customer_interactions", "crm/customer_interactions.json", "customer_interactions"},
		{"leave_types", "hr/leave_types.json", "leave_types"},
		{"leave_requests", "hr/leave_requests.json", "leave_requests"},
		{"leave_balances", "hr/leave_balances.json", "leave_balances"},
		{"attendance", "hr/attendance.json", "attendance"},
		{"time_logs", "hr/time_logs.json", "time_logs"},
		{"webhooks", "ops/webhooks.json", "webhooks"},
		{"import_histories", "ops/import_histories.json", "import_histories"},

		// ── Development seed data (FK-safe order) ───────────────────────────────
		// Reference / config + transactional demo data for previously-empty tables.
		// Files live under tenants/<TENANT>/companies/<CO>/<area>/ or
		// directly in <profile>/<area>/. Parents are seeded above so all FKs resolve.
		// Within this block, parents precede children.
		{"role_permissions", "role_permissions.json", "role_permissions"},
		{"customer_groups", "crm/customer_groups.json", "customer_groups"},
		{"cost_centers", "finance/cost_centers.json", "cost_centers"},
		{"salary_components", "hr/salary_components.json", "salary_components"},
		{"payroll_tax_brackets", "hr/payroll_tax_brackets.json", "payroll_tax_brackets"},
		{"rfqs", "procurement/rfqs.json", "rfqs"},
		{"quotations", "procurement/quotations.json", "quotations"},
		{"batches", "inventory/batches.json", "batches"},
		{"stock_counts", "inventory/stock_counts.json", "stock_counts"},
		{"stock_transfers", "inventory/stock_transfers.json", "stock_transfers"},
		{"stock_adjustments", "inventory/stock_adjustments.json", "stock_adjustments"},
		{"stock_reservations", "inventory/stock_reservations.json", "stock_reservations"},
		{"landed_costs", "inventory/landed_costs.json", "landed_costs"},
		{"payroll_runs", "hr/payroll_runs.json", "payroll_runs"},
		{"projects", "hr/projects.json", "projects"},
		{"coupons", "pos/coupons.json", "coupons"},
		{"parked_orders", "pos/parked_orders.json", "parked_orders"},
		{"end_of_day_snapshots", "pos/end_of_day_snapshots.json", "end_of_day_snapshots"},
		{"dashboard_definitions", "ops/dashboard_definitions.json", "dashboard_definitions"},
		{"decision_tables", "ops/decision_tables.json", "decision_tables"},
		{"logic_bundle_templates", "ops/logic_bundle_templates.json", "logic_bundle_templates"},
		{"workflow_tags", "ops/workflow_tags.json", "workflow_tags"},
		{"workflow_templates", "ops/workflow_templates.json", "workflow_templates"},
		{"workflows", "ops/workflows.json", "workflows"},
		{"budgets", "finance/budgets.json", "budgets"},
		{"fixed_assets", "finance/fixed_assets.json", "fixed_assets"},
		{"depreciation_schedules", "finance/depreciation_schedules.json", "depreciation_schedules"},
		{"payslips", "hr/payslips.json", "payslips"},
		{"payslip_lines", "hr/payslip_lines.json", "payslip_lines"},
		{"payroll_liabilities", "hr/payroll_liabilities.json", "payroll_liabilities"},
		{"vendor_quotations", "procurement/vendor_quotations.json", "vendor_quotations"},
		{"serial_numbers", "inventory/serial_numbers.json", "serial_numbers"},
		{"stock_count_items", "inventory/stock_count_items.json", "stock_count_items"},
		{"stock_transfer_items", "inventory/stock_transfer_items.json", "stock_transfer_items"},
		{"dashboard_widget_instances", "ops/dashboard_widget_instances.json", "dashboard_widget_instances"},
		{"template_partials", "ops/template_partials.json", "template_partials"},
	}
}

// Run executes platform seed: all entities from <profile>/*.json in FK dependency order.
// User roles are seeded after Run; cmd/seed seeds users after employees within the transaction.
func (s *Seeder) Run(ctx context.Context) error {
	root := s.seedDataRoot()
	if root == "" {
		return fmt.Errorf("seed data directory not found for profile %q", s.profile)
	}
	if _, err := secureReadFileAt(root, filepath.Join(root, s.profile, "modules.json")); err != nil {
		return fmt.Errorf("load modules seed for profile %q: %w", s.profile, err)
	}
	steps, err := seedStepsFromRoot(root, s.profile)
	if err != nil {
		return fmt.Errorf("load seed steps: %w", err)
	}
	lctx := logging.WithOperation(ctx, "seed", "run")

	logging.InfraEvent(
		lctx, slog.LevelInfo, "seed.run.started",
		slog.String("mode", s.profile),
		slog.String("profile", s.profile),
	)

	if s.DryRun {
		s.printDryRunSummary(steps)
		return nil
	}
	if err := s.decideSharedTenants(ctx); err != nil {
		return err
	}

	// The seed is one transaction, all or nothing. Seeding at boot can meet
	// the previous build's jobs writing the same rows (a renewal job on a
	// seeded subscription); a deadlock or serialization failure aborts the
	// whole transaction, which is then safe to run again.
	for attempt := 1; ; attempt++ {
		err := s.runSteps(ctx, lctx, root, steps)
		if err == nil || attempt == seedTxAttempts || !retryableSeedError(err) {
			return err
		}
		logging.InfraEvent(lctx, slog.LevelWarn, "seed.run.retry", slog.Int("attempt", attempt), logging.ErrorAttr(err))
		if sleepErr := safe.SleepContext(ctx, time.Duration(attempt)*250*time.Millisecond); sleepErr != nil {
			return sleepErr
		}
	}
}

// seedTxAttempts bounds the seed transaction's runs after a deadlock.
const seedTxAttempts = 3

// retryableSeedError is a deadlock or serialization failure: the transaction
// was rolled back and running it again can succeed.
func retryableSeedError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001")
}

// runSteps runs every seed step in one transaction and commits it.
func (s *Seeder) runSteps(ctx, lctx context.Context, root string, steps []SeedStep) error {
	totalStart := time.Now()
	var completedSteps int
	usersSeeded := false

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("seed: begin master tx: %w", err)
	}
	// Seed rows are platform catalog rows or name their own tenant: the
	// tables are under FORCE ROW LEVEL SECURITY, so the master transaction
	// runs as a role that bypasses it (as the platform operator upsert does).
	if err := RequireRLSBypassRole(ctx, tx); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("seed: %w", err)
	}
	if _, err := tx.Exec(ctx, "SET CONSTRAINTS rfqs_awarded_quotation_scope_fkey DEFERRED"); err != nil {
		_ = tx.Rollback(ctx)
		return fmt.Errorf("seed: defer rfq award reference: %w", err)
	}
	s.inserted = nil
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	prevExec := s.exec
	s.exec = tx
	defer func() {
		s.exec = prevExec
	}()

	for _, step := range steps {
		start := time.Now()
		var err error
		switch step.Name {
		case "tenant_logic_templates":
			err = s.seedMergedTenantTemplates(ctx, step.Name, step.FileName)
		default:
			err = s.seedGenericEntities(ctx, step.FileName, step.TableName)
		}
		if err != nil {
			lctx := logging.WithOperation(ctx, "seed", "run")
			logging.InfraEvent(
				lctx, slog.LevelError, "seed.run.step_failed",
				slog.String("step", step.Name),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
				logging.ErrorAttr(err),
			)
			return fmt.Errorf("seed %s: %w", step.Name, err)
		}
		if step.Name == "employees" {
			if err := runUsersSeed(ctx, s.exec, root, s.profile, s.skipTenants); err != nil {
				return fmt.Errorf("seed users after employees: %w", err)
			}
			usersSeeded = true
		}
		if step.Name == "workflows" {
			if err := s.syncWorkflowTagMappingsFromSeed(ctx); err != nil {
				return fmt.Errorf("seed sync_workflow_tag_mappings: %w", err)
			}
		}
		completedSteps++
		lctx := logging.WithOperation(ctx, "seed", "run")
		logging.InfraEvent(
			lctx, slog.LevelInfo, "seed.run.step_ok",
			slog.String("step", step.Name),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	}
	if !usersSeeded {
		if err := runUsersSeed(ctx, s.exec, root, s.profile, s.skipTenants); err != nil {
			return fmt.Errorf("seed users after catalog: %w", err)
		}
	}

	if err := s.refreshPartyBalancesForSeed(ctx); err != nil {
		return fmt.Errorf("seed party balances: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("seed: commit master tx: %w", err)
	}
	committed = true
	logging.InfraEvent(
		lctx, slog.LevelInfo, "seed.run.complete",
		slog.String("mode", s.profile),
		slog.Int("steps_completed", completedSteps),
		slog.Int64("total_duration_ms", time.Since(totalStart).Milliseconds()),
	)
	return nil
}

func seedDryRunDataRoot(profileDataDir, envDir, cwd string, exists func(string) bool) string {
	if profileDataDir != "" {
		return filepath.Dir(profileDataDir)
	}
	if envDir != "" {
		return envDir
	}
	for _, base := range []string{"", "backend"} {
		dir := filepath.Join(cwd, base, "db", "seed", "data")
		if exists(dir) {
			return dir
		}
	}
	return ""
}

func (s *Seeder) printDryRunSummary(steps []SeedStep) {
	cwd, _ := os.Getwd()
	root := seedDryRunDataRoot(s.profileDataDir(), os.Getenv("SEED_DATA_DIR"), cwd, func(dir string) bool {
		_, err := os.Stat(dir)
		return err == nil
	})
	dctx := logging.RootContext("seed", "dry_run")
	logging.InfraEvent(
		dctx, slog.LevelInfo, "seed.dryrun.summary",
		slog.String("mode", s.profile),
		slog.String("profile", s.profile),
	)
	for _, step := range steps {
		n := s.countRecordsForStep(root, step)
		logging.InfraEvent(
			dctx, slog.LevelInfo, "seed.dryrun.step",
			slog.String("step", step.Name),
			slog.Int("records", n),
		)
	}
	usersPath, err := ResolveUsersJSONPath(root, s.profile)
	if err == nil {
		if data, err := os.ReadFile(usersPath); err == nil { // #nosec G304
			var users []map[string]any
			if json.Unmarshal(data, &users) == nil {
				emails := emailsFromUsers(users)
				sort.Strings(emails)
				logging.InfraEvent(
					dctx, slog.LevelInfo, "seed.dryrun.users",
					slog.String("path", usersPath),
					slog.Int("count", len(users)),
					slog.String("user_addrs_fp", logging.EventID(strings.Join(emails, "|"))),
				)
			}
		}
	}
}

func emailsFromUsers(users []map[string]any) []string {
	out := make([]string, 0, len(users))
	for _, u := range users {
		if e, ok := u["email"].(string); ok && e != "" {
			out = append(out, e)
		}
	}
	return out
}

func (s *Seeder) countRecordsForStep(root string, step SeedStep) int {
	if root == "" {
		return 0
	}
	merged, err := LoadMergedJSON(root, s.profile, step.FileName)
	if err != nil || merged == nil {
		return 0
	}
	return len(merged)
}
