package seed

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (s *Seeder) seedGenericEntities(ctx context.Context, filename, tableName string) error {
	keyColumn := "id"
	if tableName == "gift_card_pins" {
		keyColumn = "gift_card_id"
	}
	var records []map[string]any
	loaded, err := s.loadMergedJSON(filename, &records)
	if err != nil {
		return err
	}
	if !loaded || len(records) == 0 {
		reason := seedFileSkipReason(loaded, len(records))
		lctx := logging.WithOperation(ctx, "seed", "import")
		logging.InfraEvent(
			lctx, slog.LevelDebug, "seed.step.skipped",
			slog.String("step", filename),
			slog.String("reason", reason),
		)
		return nil
	}
	clearServiceCreatedByIDs(records)
	if tableName == "modules" {
		if err := s.reconcileModuleSeedIDs(ctx, records); err != nil {
			return fmt.Errorf("seed %s: %w", filename, err)
		}
	}
	// employees: omit user_id on insert to avoid FK violations (users are seeded later).
	// LinkEmployeeUsers reloads employees.json after SeedUsers and sets user_id from the file.
	if err := prepareEmployeeSeedPIN(filename, s.profile, records); err != nil {
		return err
	}
	if filename == "tenant/tenant_modules.json" {
		for _, rec := range records {
			moduleID, _ := rec["module_id"].(string)
			if existingID, ok := s.moduleSeedIDs[moduleID]; ok {
				rec["module_id"] = existingID
			}
		}
		if err := s.validateTenantModulesByExistingModules(ctx, records); err != nil {
			return fmt.Errorf("seed %s: %w", filename, err)
		}
	}
	insertOnly := make([]bool, len(records))
	for i, rec := range records {
		insertOnly[i] = isInsertOnlyRecord(rec) || sealedAccountingRow(tableName, rec)
	}
	stripSeedMetadataKeys(records)
	// Validate fixture fields against the table before writing any rows.
	validCols, err := s.tableColumns(ctx, tableName)
	if err != nil {
		return fmt.Errorf("seed %s: %w", filename, err)
	}
	// Backfill missing tenant_id from company_id only when the table has a tenant_id column.
	if validCols["tenant_id"] {
		records, err = s.backfillTenantID(ctx, tableName, records)
		if err != nil {
			return fmt.Errorf("seed %s: backfill tenant_id: %w", filename, err)
		}
	}
	keySet := make(map[string]struct{})
	for _, rec := range records {
		for k := range rec {
			if err := validateSeedColumn(filename, tableName, k, validCols); err != nil {
				return err
			}
			keySet[k] = struct{}{}
		}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		lctx := logging.WithOperation(ctx, "seed", "import")
		logging.InfraEvent(
			lctx, slog.LevelDebug, "seed.step.skipped",
			slog.String("step", filename),
			slog.String("reason", "no matching columns in table"),
		)
		return nil
	}
	if keyColumn == "id" {
		keys = moveSeedIDFirst(keys)
	}
	quotedCols, placeholders, updates := seedUpsertFragments(keys)
	if tableName == "gift_card_pins" {
		updates = nil
	}
	quotedTable := quoteSeedIdent(tableName)
	statements := seedRowStatements{
		upsert:     buildGenericSeedUpsertSQL(tableName, quotedCols, placeholders, updates, keyColumn),
		insertOnly: buildInsertOnlySQL(quotedTable, quotedCols, placeholders, keyColumn),
	}
	affected, err := s.upsertSeedRows(ctx, filename, tableName, statements, keyColumn, keys, records, insertOnly)
	if err != nil {
		return err
	}
	lctx := logging.WithOperation(ctx, "seed", "import")
	logging.InfraEvent(lctx, slog.LevelInfo, "seed.step.complete",
		slog.String("step", filename),
		slog.Int("total", len(records)),
		slog.Int64("affected", affected),
	)
	return nil
}

func validateSeedColumn(filename, tableName, field string, validCols map[string]bool) error {
	if !safeColumn.MatchString(field) {
		return fmt.Errorf("seed %s: invalid field name %q", filename, field)
	}
	if !validCols[field] {
		return fmt.Errorf("seed %s: field %q is not a column of %s", filename, field, tableName)
	}
	return nil
}

// seedRowStatements are the two ways a row is written: upserted, or inserted
// only when the database lacks it (rows of an insert-only scope).
type seedRowStatements struct {
	upsert     string
	insertOnly string
}

func (s *Seeder) upsertSeedRows(
	ctx context.Context,
	filename, tableName string,
	statements seedRowStatements,
	keyColumn string,
	keys []string,
	records []map[string]any,
	insertOnly []bool,
) (int64, error) {
	var affected int64
	for i, rec := range records {
		idStr, _ := rec[keyColumn].(string)
		if strings.TrimSpace(idStr) == "" {
			return 0, fmt.Errorf("seed %s: row missing %s", filename, keyColumn)
		}
		args := make([]any, len(keys))
		for j, k := range keys {
			args[j] = toPGValue(rec[k], k)
		}
		sql := statements.upsert
		if insertOnly[i] {
			sql = statements.insertOnly
		}
		tag, err := s.exec.Exec(ctx, sql, args...)
		if err != nil {
			return 0, fmt.Errorf("seed %s row %s=%s: %w", filename, keyColumn, idStr, err)
		}
		if insertOnly[i] {
			s.recordInserted(tableName, idStr)
		}
		affected += tag.RowsAffected()
	}
	return affected, nil
}

func (s *Seeder) recordInserted(tableName, key string) {
	if s.inserted == nil {
		s.inserted = make(map[string][]string)
	}
	s.inserted[tableName] = append(s.inserted[tableName], key)
}

// seededRowFilter limits a follow-up step to the rows this run seeds: every
// row on the development profile (nil, no filter), and outside it the rows of
// the shared bundles it imports (never an empty filter's NULL). A finished
// bundle is skipped, so its live rows are never touched again.
func (s *Seeder) seededRowFilter(tableName string) any {
	if isDemoSeedProfile(s.profile) {
		return nil
	}
	ids := s.inserted[tableName]
	if ids == nil {
		ids = []string{}
	}
	return ids
}

var sealedAccountingStatuses = []string{"posted", "reversed", "voided"}

func sealsAccountingRows(tableName string) bool {
	return tableName == "journals" || tableName == "transaction_ledgers"
}

func sealedAccountingRow(tableName string, rec map[string]any) bool {
	return sealsAccountingRows(tableName) && slices.Contains(sealedAccountingStatuses,
		strings.ToLower(strings.TrimSpace(fmt.Sprint(rec["status"]))))
}

func buildGenericSeedUpsertSQL(tableName string, quotedCols, placeholders, updates []string, keyColumn string) string {
	quotedTable := quoteSeedIdent(tableName)
	sql := buildUpsertSQL(quotedTable, quotedCols, placeholders, updates, keyColumn)
	if len(updates) == 0 || !sealsAccountingRows(tableName) {
		return sql
	}
	// A stale fixture may still say draft after the stored row was posted.
	return sql + ` WHERE lower(btrim(COALESCE(` + quotedTable + `."status"::text, ''))) NOT IN ('` +
		strings.Join(sealedAccountingStatuses, "', '") + `')`
}
