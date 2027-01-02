package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ResolveUserIDByBadge looks up the user_id for a badge_id on an employee of
// the given company (HR's, through hr.till_staff). Returns ("", nil) when not
// found, when there is no company to scope the lookup to, or when HR is not
// available.
func (s *Store) ResolveUserIDByBadge(ctx context.Context, tenantID, companyID, badgeID string) (string, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	if badgeID == "" || companyID == "" || s.Staff == nil {
		return "", nil
	}
	staff, ok, err := s.Staff(ctx)
	if err != nil {
		return "", fmt.Errorf("pos: resolve badge: %w", err)
	}
	if !ok {
		return "", nil
	}
	userID, err := staff.UserIDByBadge(ctx, tenantID, companyID, badgeID)
	if err != nil {
		return "", fmt.Errorf("pos: resolve badge: %w", err)
	}
	return userID, nil
}

// ResolveUserIDByPINFingerprint looks up the user_id whose company-scoped PIN
// fingerprint matches (HR's, through hr.till_staff). Returns ("", nil) when
// not found, when company or fingerprints are empty, or when HR is unavailable.
func (s *Store) ResolveUserIDByPINFingerprint(ctx context.Context, tenantID, companyID string, fingerprints []string) (string, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	if len(fingerprints) == 0 || companyID == "" || s.Staff == nil {
		return "", nil
	}
	staff, ok, err := s.Staff(ctx)
	if err != nil {
		return "", fmt.Errorf("pos: resolve pin fingerprint: %w", err)
	}
	if !ok {
		return "", nil
	}
	userID, err := staff.UserIDByPINFingerprint(ctx, tenantID, companyID, fingerprints)
	if err != nil {
		return "", fmt.Errorf("pos: resolve pin fingerprint: %w", err)
	}
	return userID, nil
}

func (s *Store) LoadCashierBundle(ctx context.Context, tenantID, companyID string) ([]types.CashierBundleItem, error) {
	return s.LoadCashierBundleForRegister(ctx, tenantID, companyID, "", "")
}

// LoadCashierBundleForRegister loads the eligible PIN-enrolled cashiers for a
// specific terminal register & location (warehouse). Staff with non-empty
// allowed_warehouse_ids or allowed_register_ids are excluded when the terminal
// does not match their assignment, and a role limited to other branches does not
// count.
func (s *Store) LoadCashierBundleForRegister(ctx context.Context, tenantID, companyID, warehouseID, registerID string) ([]types.CashierBundleItem, error) {
	ctx = postgres.ReadQueryCtx(ctx, s.Db)
	staff, err := s.tillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: strings.TrimSpace(companyID)})
	if err != nil {
		return nil, fmt.Errorf("pos: cashier bundle staff: %w", err)
	}
	if len(staff) == 0 {
		return []types.CashierBundleItem{}, nil
	}
	if warehouseID != "" || registerID != "" {
		filtered := make([]plugincaps.TillStaffRecord, 0, len(staff))
		for _, rec := range staff {
			pin := types.PinRecord{
				AllowedWarehouseIDs: rec.AllowedWarehouseIDs,
				AllowedRegisterIDs:  rec.AllowedRegisterIDs,
			}
			if pin.IsAllowedOn(warehouseID, registerID) {
				filtered = append(filtered, rec)
			}
		}
		staff = filtered
		if len(staff) == 0 {
			return []types.CashierBundleItem{}, nil
		}
	}
	accessEnds := map[string]int64{}
	for _, rec := range staff {
		if rec.AccessEndsAt != nil {
			accessEnds[rec.ID] = rec.AccessEndsAt.Unix()
		}
	}
	var till *string
	if warehouseID != "" || registerID != "" {
		till = &warehouseID
	}
	staffJSON, err := json.Marshal(staffAtTill(staff, till))
	if err != nil {
		return nil, fmt.Errorf("pos: cashier bundle staff: %w", err)
	}

	// pin_hash is selected solely to filter out cashiers with no enrolled PIN;
	// it is intentionally NOT mapped onto CashierBundleItem so that bcrypt hashes
	// are never sent to POS terminals over the wire (DI-005).
	q := `SELECT
		u.id,
		COALESCE(e.id, '') AS employee_id,
		COALESCE(NULLIF(u.full_name, ''), NULLIF(e.full_name, ''), u.email, '') AS full_name,
		` + posRoleTierSQL + ` AS role_tier,
		` + tillRoleSQL + ` AS role,
		` + accountRoleNameSQL + ` AS role_name,
		COALESCE(e.pos_pin_hash, '') AS pin_hash,
		COALESCE(u.updated_at, NOW()) AS updated_at,
		NULLIF(e.badge_id, '') AS badge_id
	FROM workspace_members u
	INNER JOIN ` + fmt.Sprintf(tillStaffRecordsetSQL, "$2") + `
		ON e.user_id = u.id::text
		AND e.tenant_id = u.tenant_id::text
		AND ` + activeEmployeeSQL + `
	INNER JOIN companies c ON c.id = e.company_id AND c.tenant_id::text = e.tenant_id
		AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
	WHERE u.tenant_id = $1
		AND ` + activeUserSQL
	args := []any{tenantID, staffJSON}
	if strings.TrimSpace(companyID) != "" {
		q += ` AND e.company_id = $3`
		args = append(args, companyID)
	}
	q += ` ORDER BY updated_at DESC, u.id, COALESCE(e.badge_id, '')`

	type cashierBundleRow struct {
		userID, employeeID, fullName, roleTier, role, roleName, pinHash string
		updatedAt                                                       time.Time
		badgeID                                                         *string
	}
	scanned, err := pagination.ScanCapped(0, func(limit, offset int32) ([]cashierBundleRow, error) {
		paged, pageArgs := pagination.AppendLimitOffset(q, args, limit, offset)
		rows, err := s.Db.Query(ctx, paged, pageArgs...)
		if err != nil {
			return nil, fmt.Errorf("pos: cashier bundle query failed: %w", err)
		}
		defer rows.Close()
		var page []cashierBundleRow
		for rows.Next() {
			var row cashierBundleRow
			if err := rows.Scan(&row.userID, &row.employeeID, &row.fullName, &row.roleTier, &row.role, &row.roleName, &row.pinHash, &row.updatedAt, &row.badgeID); err != nil {
				return nil, fmt.Errorf("pos: cashier bundle scan failed: %w", err)
			}
			page = append(page, row)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("pos: cashier bundle rows failed: %w", err)
		}
		return page, nil
	})
	if err != nil {
		return nil, err
	}

	// The roster keeps the query's order; ranging over the map shuffled the
	// terminal's cashier picker on every load.
	itemsByUser := map[string]*types.CashierBundleItem{}
	var order []string
	for _, row := range scanned {
		userID, employeeID, fullName, roleTier, pinHash := row.userID, row.employeeID, row.fullName, row.roleTier, row.pinHash
		updatedAt := row.updatedAt
		badgeID := row.badgeID
		// Only include cashiers that have a PIN enrolled; the hash itself is
		// discarded here and never placed into the response DTO.
		if strings.TrimSpace(pinHash) == "" {
			continue
		}
		entry, ok := itemsByUser[userID]
		if !ok {
			entry = &types.CashierBundleItem{
				UserID:     userID,
				EmployeeID: employeeID,
				FullName:   fullName,
				RoleTier:   roleTier,
				Role:       row.role,
				RoleName:   row.roleName,
				BadgeIDs:   []string{},
				UpdatedAt:  updatedAt.Unix(),

				AccessEndsAt: accessEnds[employeeID],
			}
			itemsByUser[userID] = entry
			order = append(order, userID)
		}
		if badgeID != nil && strings.TrimSpace(*badgeID) != "" {
			found := false
			for _, existing := range entry.BadgeIDs {
				if existing == *badgeID {
					found = true
					break
				}
			}
			if !found {
				entry.BadgeIDs = append(entry.BadgeIDs, *badgeID)
			}
		}
	}

	out := make([]types.CashierBundleItem, 0, len(order))
	for _, userID := range order {
		out = append(out, *itemsByUser[userID])
	}
	return out, nil
}
