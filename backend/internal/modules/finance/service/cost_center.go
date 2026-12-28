package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// journalTypeReversal is a journal whose lines undo a posted one's, line by
// line: each stays in the cost center of the line it undoes, and a line
// without one stays unassigned.
const journalTypeReversal = "reversal"

// stampCostCenters puts the cost center on each line of a journal being
// posted: the line's own, else what the line, or the journal, comes from
// (plugincaps.CostSource). It is the one place a default is resolved, so every
// module's postings follow the same rule. A line nothing names a cost center
// for is unassigned.
func (s *DefaultService) stampCostCenters(ctx context.Context, journal *types.Journal, entries []types.TransactionLedger) ([]types.TransactionLedger, error) {
	sourced := journal.CostSource != (plugincaps.CostSource{})
	for _, e := range entries {
		sourced = sourced || e.CostCenterID != "" || e.CostSource != (plugincaps.CostSource{})
	}
	if !sourced {
		return entries, nil
	}
	if journal.JournalType != journalTypeReversal {
		if key := journal.CostSource.Reverses; key != "" {
			mirrored, err := s.mirrorPostedJournal(ctx, journal, key, entries)
			if err != nil {
				return nil, err
			}
			if mirrored != nil {
				journal.Entries = nil
				return mirrored, nil
			}
		}
		resolver, err := s.newCostCenterResolver(ctx, journal.TenantID, journal.CompanyID)
		if err != nil {
			return nil, err
		}
		if key := journal.CostSource.Follows; key != "" && len(resolver.centers) > 0 {
			center, posted, err := s.journalCostCenter(ctx, journal, key)
			if err != nil {
				return nil, err
			}
			if posted {
				journal.CostSource = plugincaps.CostSource{CostCenterID: center}
			}
		}
		for i := range entries {
			if err := resolver.stamp(ctx, &entries[i], journal.CostSource); err != nil {
				return nil, err
			}
		}
	}
	raw, err := entriesWithCostCenters(journal.Entries, entries)
	if err != nil {
		return nil, err
	}
	journal.Entries = raw
	return entries, nil
}

// mirrorPostedJournal is the posted journal under key turned around, for a
// journal undoing it. Nil when there is none, or when it is not what the lines
// undo.
func (s *DefaultService) mirrorPostedJournal(ctx context.Context, journal *types.Journal, key string, entries []types.TransactionLedger) ([]types.TransactionLedger, error) {
	original, err := s.financeRepo.GetJournalByDedupeKey(ctx, journal.TenantID, journal.CompanyID, key)
	if err != nil {
		return nil, fmt.Errorf("look up the journal being undone: %w", err)
	}
	if original == nil {
		return nil, nil
	}
	lines, err := s.reversalLinesForJournal(ctx, journal.TenantID, journal.CompanyID, original.ID)
	if err != nil {
		return nil, err
	}
	decimals, err := s.ledgerDecimals(ctx, journal.TenantID, journal.CompanyID)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 || !maps.Equal(netByAccount(lines, decimals), netByAccount(entries, decimals)) {
		return nil, nil
	}
	stampLedgerLines(lines, journal)
	for i := range lines {
		applyLedgerEntrySide(&lines[i])
		lines[i].Status = journal.Status
	}
	return lines, nil
}

// journalCostCenter is the cost center the posted journal under key was booked
// to, "" when its lines have none, and whether there is such a journal.
func (s *DefaultService) journalCostCenter(ctx context.Context, journal *types.Journal, key string) (center string, posted bool, err error) {
	original, err := s.financeRepo.GetJournalByDedupeKey(ctx, journal.TenantID, journal.CompanyID, key)
	if err != nil {
		return "", false, fmt.Errorf("look up the journal being given back: %w", err)
	}
	if original == nil {
		return "", false, nil
	}
	lines, err := s.journalLines(ctx, journal.TenantID, journal.CompanyID, original.ID)
	if err != nil {
		return "", false, err
	}
	for _, line := range lines {
		if center = crud.Stringify(line["cost_center_id"]); center != "" {
			break
		}
	}
	return center, len(lines) > 0, nil
}

// netByAccount is debit less credit per account, in minor units, for the
// accounts that do not net to zero.
func netByAccount(entries []types.TransactionLedger, decimals int) map[string]int64 {
	out := map[string]int64{}
	for _, e := range entries {
		debit, _ := ledgerMinor(e.Debit, decimals)
		credit, _ := ledgerMinor(e.Credit, decimals)
		out[e.AccountID] += debit - credit
	}
	maps.DeleteFunc(out, func(_ string, v int64) bool { return v == 0 })
	return out
}

// entriesWithCostCenters puts the lines' cost centers into the journal's entries
// document, which the Journals page and exports read. The document is left as
// it is when it does not have one entry per line.
func entriesWithCostCenters(raw json.RawMessage, entries []types.TransactionLedger) (json.RawMessage, error) {
	text := strings.TrimSpace(string(raw))
	assigned := strings.Contains(text, `"cost_source"`)
	for _, e := range entries {
		assigned = assigned || e.CostCenterID != ""
	}
	if !assigned || text == "" || text == "null" || text == "[]" {
		return raw, nil
	}
	var lines []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &lines); err != nil || len(lines) != len(entries) {
		//nolint:nilerr // intentional fallback/not-found return
		return raw, nil
	}
	for i, line := range lines {
		delete(line, "cost_source")
		delete(line, "cost_center_id")
		if id := entries[i].CostCenterID; id != "" {
			quoted, err := json.Marshal(id)
			if err != nil {
				return nil, fmt.Errorf("encode cost center: %w", err)
			}
			line["cost_center_id"] = quoted
		}
	}
	out, err := json.Marshal(lines)
	if err != nil {
		return nil, fmt.Errorf("encode journal entries: %w", err)
	}
	return out, nil
}

// costCenterResolver finds the cost centers of one company's postings.
type costCenterResolver struct {
	s                   *DefaultService
	tenantID, companyID string
	centers             []types.CostCenter
	byID                map[string]types.CostCenter
	defaults            map[types.CostCenterDefault]string
	resolved            map[plugincaps.CostSource]string
}

func (s *DefaultService) newCostCenterResolver(ctx context.Context, tenantID, companyID string) (*costCenterResolver, error) {
	r := &costCenterResolver{s: s, tenantID: tenantID, companyID: companyID, resolved: map[plugincaps.CostSource]string{}}
	centers, err := s.financeRepo.CostCenters(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	r.centers, r.byID = centers, make(map[string]types.CostCenter, len(centers))
	for _, c := range centers {
		r.byID[c.ID] = c
	}
	return r, nil
}

func (r *costCenterResolver) stamp(ctx context.Context, line *types.TransactionLedger, journal plugincaps.CostSource) error {
	if line.CostCenterID != "" {
		if _, ok := r.byID[line.CostCenterID]; !ok {
			return apperr.Validation("the cost center on a line was not found in this company")
		}
		return nil
	}
	for _, source := range []plugincaps.CostSource{line.CostSource, journal} {
		id, err := r.resolve(ctx, source)
		if err != nil {
			return err
		}
		if id != "" {
			line.CostCenterID = id
			return nil
		}
	}
	return nil
}

// resolve is the cost center a source names, or "".
func (r *costCenterResolver) resolve(ctx context.Context, source plugincaps.CostSource) (string, error) {
	source.Reverses, source.Follows = "", ""
	if len(r.centers) == 0 || source == (plugincaps.CostSource{}) {
		return "", nil
	}
	if id, ok := r.resolved[source]; ok {
		return id, nil
	}
	id, err := r.lookup(ctx, source)
	if err != nil {
		return "", err
	}
	r.resolved[source] = id
	return id, nil
}

func (r *costCenterResolver) lookup(ctx context.Context, source plugincaps.CostSource) (string, error) {
	// The one a person chose was checked when they chose it, so a cost center
	// made inactive since still takes the document it is on.
	if _, ok := r.byID[source.CostCenterID]; ok {
		return source.CostCenterID, nil
	}
	if id, err := r.departmentCostCenter(ctx, source); err != nil || id != "" {
		return id, err
	}
	if source.RegisterID == "" && source.WarehouseID == "" {
		return "", nil
	}
	if id, err := r.defaultFor(ctx, types.CostSourceRegister, source.RegisterID); err != nil || id != "" {
		return id, err
	}
	if source.WarehouseID == "" && r.s.registers != nil {
		registers, err := r.s.registers(ctx)
		if err != nil && !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return "", err
		}
		if err == nil {
			if source.WarehouseID, _, err = registers.RegisterWarehouse(ctx, r.tenantID, r.companyID, source.RegisterID); err != nil {
				return "", fmt.Errorf("look up the till's warehouse: %w", err)
			}
		}
	}
	return r.defaultFor(ctx, types.CostSourceWarehouse, source.WarehouseID)
}

// defaultFor is the active cost center a warehouse or a till is booked to.
func (r *costCenterResolver) defaultFor(ctx context.Context, sourceType, sourceID string) (string, error) {
	if sourceID == "" {
		return "", nil
	}
	if r.defaults == nil {
		rows, err := r.s.financeRepo.CostCenterDefaults(ctx, r.tenantID, r.companyID)
		if err != nil {
			return "", err
		}
		r.defaults = make(map[types.CostCenterDefault]string, len(rows))
		for _, d := range rows {
			r.defaults[types.CostCenterDefault{SourceType: d.SourceType, SourceID: d.SourceID}] = d.CostCenterID
		}
	}
	id := r.defaults[types.CostCenterDefault{SourceType: sourceType, SourceID: sourceID}]
	if !r.byID[id].Active {
		return "", nil
	}
	return id, nil
}

// departmentCostCenter is the active cost center the source's department, or
// its employee's, names (departments.cost_center: the code, else the name).
func (r *costCenterResolver) departmentCostCenter(ctx context.Context, source plugincaps.CostSource) (string, error) {
	departmentID := source.DepartmentID
	if departmentID == "" && source.EmployeeID != "" {
		employee, err := r.row(ctx, "Employee", source.EmployeeID)
		if err != nil {
			return "", err
		}
		departmentID = crud.Stringify(employee["department_id"])
	}
	if departmentID == "" {
		return "", nil
	}
	department, err := r.row(ctx, "Department", departmentID)
	if err != nil {
		return "", err
	}
	return r.named(crud.Stringify(department["cost_center"])), nil
}

func (r *costCenterResolver) row(ctx context.Context, entity, id string) (map[string]any, error) {
	row, err := r.s.Repo().Get(ctx, entity, id)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, fmt.Errorf("look up the cost center of a posting: %w", err)
	}
	if row == nil || !rowInScope(row, r.tenantID, r.companyID) {
		return nil, nil
	}
	return row, nil
}

// named is the active cost center with this code, else the only active one
// with this name.
func (r *costCenterResolver) named(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	byName := ""
	for _, c := range r.centers {
		switch {
		case !c.Active:
		case strings.EqualFold(strings.TrimSpace(c.Code), ref):
			return c.ID
		case strings.EqualFold(strings.TrimSpace(c.Name), ref):
			if byName != "" {
				return ""
			}
			byName = c.ID
		}
	}
	return byName
}

// checkLineCostCenters refuses a line naming a cost center that is not an
// active one of the company.
func (s *DefaultService) checkLineCostCenters(ctx context.Context, tenantID, companyID string, lines []types.TransactionLedger) error {
	ids := make([]string, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.CostCenterID)
	}
	return s.checkCostCenters(ctx, tenantID, companyID, ids...)
}

// checkCostCenters refuses an id that is not an active cost center of the
// company; "" is no choice.
func (s *DefaultService) checkCostCenters(ctx context.Context, tenantID, companyID string, ids ...string) error {
	chosen := map[string]bool{}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			chosen[id] = true
		}
	}
	if len(chosen) == 0 {
		return nil
	}
	centers, err := s.financeRepo.CostCenters(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	for _, c := range centers {
		if !chosen[c.ID] {
			continue
		}
		if !c.Active {
			return apperr.Validation("cost center " + c.Label() + " is inactive; choose an active one")
		}
		delete(chosen, c.ID)
	}
	if len(chosen) > 0 {
		return apperr.Validation("the cost center was not found in this company")
	}
	return nil
}
