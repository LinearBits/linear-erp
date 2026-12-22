package authcore

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ownScopeEntities are the record types a role set to "only their own
// records" can also be held to (data_scope.records), beyond the ones every
// own-records role is (generatedDataScopeEntities), by entity name. Each names
// who created it.
var ownScopeEntities = map[string]bool{
	"creditnote":       true,
	"customer":         true,
	"goodsreceipt":     true,
	"payment":          true,
	"purchaseorder":    true,
	"quotation":        true,
	"stockadjustment":  true,
	"stockcount":       true,
	"stocktransfer":    true,
	"timesheet":        true,
	"vendorbill":       true,
	"vendorcreditnote": true,
}

// branchColumns say where an entity's records name a branch: the warehouse
// itself, or the register, which stands in one. A record type that is not
// listed belongs to the company as a whole and is not narrowed by branch. Keys
// are entity names: one permission can open several record types.
type branchColumns struct {
	warehouse []string
	register  string
	// owned: a record that names no branch is still shown to whoever wrote it.
	owned bool
}

var branchEntities = map[string]branchColumns{
	"warehouse":          {warehouse: []string{"id"}},
	"register":           {warehouse: []string{"warehouse_id"}},
	"stocklevel":         {warehouse: []string{"warehouse_id"}},
	"stockmovement":      {warehouse: []string{"warehouse_id", "to_warehouse_id"}},
	"stockadjustment":    {warehouse: []string{"warehouse_id"}, owned: true},
	"stocktransfer":      {warehouse: []string{"from_warehouse_id", "to_warehouse_id"}, owned: true},
	"stockcount":         {warehouse: []string{"warehouse_id"}, owned: true},
	"stockreservation":   {warehouse: []string{"warehouse_id"}},
	"serialnumber":       {warehouse: []string{"warehouse_id"}},
	"goodsreceipt":       {warehouse: []string{"warehouse_id"}, owned: true},
	"forecastmodel":      {warehouse: []string{"warehouse_id"}},
	"forecastprediction": {warehouse: []string{"warehouse_id"}},
	"invoice":            {warehouse: []string{"warehouse_id"}, owned: true},
	"sale":               {register: "register_id", owned: true},
	"return":             {register: "register_id", owned: true},
	"cashiersession":     {register: "register_id"},
	"cashmovement":       {register: "register_id"},
	"cashierledger":      {register: "register_id"},
	"endofdaysnapshot":   {register: "register_id"},
	"parkedorder":        {register: "register_id"},
	"poskitchenticket":   {register: "register_id"},
	"posdevice":          {register: "register_id"},
	"posterminalconfig":  {register: "register_id"},
	"posauditlog":        {register: "register_id"},
	"transactionledger":  {register: "register_id"},
}

// BranchRegisterLookup lists the registers standing in warehouseIDs.
type BranchRegisterLookup func(ctx context.Context, tenantID string, warehouseIDs []string) ([]string, error)

var (
	branchRegistersMu sync.RWMutex
	branchRegisters   BranchRegisterLookup
)

// SetBranchRegisterLookup registers how a branch's registers are found; the
// module that owns registers sets it at startup.
func SetBranchRegisterLookup(fn BranchRegisterLookup) {
	branchRegistersMu.Lock()
	branchRegisters = fn
	branchRegistersMu.Unlock()
}

// registersIn are the registers in the branches. A branch whose registers
// cannot be read shows no till records rather than all of them.
func registersIn(ctx context.Context, tenantID string, warehouseIDs []string) []string {
	branchRegistersMu.RLock()
	lookup := branchRegisters
	branchRegistersMu.RUnlock()
	if lookup == nil || len(warehouseIDs) == 0 {
		return nil
	}
	ids, err := lookup(ctx, tenantID, warehouseIDs)
	if err != nil {
		logging.LogInfraWarning(ctx, "auth.branch_registers.lookup_failed", "auth.registersIn", "lookup", err)
		return nil
	}
	return ids
}

// grantBranches are the branches a role is held to. limited is false for a
// role that covers the whole company; a role set to "chosen branches" on an
// assignment that names none is limited to nothing.
func grantBranches(ctx context.Context, g tenant.RoleGrant, tenantID string) (ids []string, limited bool) {
	if tenant.IsTenantAdminRole(g.Role) {
		return nil, false
	}
	for _, id := range g.WarehouseIDs {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(g.WarehouseIDs) > 0 {
		return ids, true
	}
	kind, _ := grantScopeType(ctx, g, tenantID)
	return nil, kind == DataScopeLocations
}

// withinBranches narrows a rule to the role's branches.
func withinBranches(ctx context.Context, scope tenant.Scope, g tenant.RoleGrant, e scopedEntity, rule rowRule) rowRule {
	columns, tied := branchEntities[e.name]
	if !tied {
		return rule
	}
	warehouses, limited := grantBranches(ctx, g, scope.TenantID)
	if !limited {
		return rule
	}
	var branch [][]rowTest
	unset := make([]rowTest, 0, len(columns.warehouse)+1)
	for _, col := range columns.warehouse {
		branch = append(branch, []rowTest{{field: col, values: warehouses}})
		unset = append(unset, rowTest{field: col, empty: true})
	}
	if columns.register != "" {
		branch = append(branch, []rowTest{{field: columns.register, values: registersIn(ctx, scope.TenantID, warehouses)}})
		unset = append(unset, rowTest{field: columns.register, empty: true})
	}
	if userID := strings.TrimSpace(scope.UserID); columns.owned && userID != "" {
		branch = append(branch, append(unset, rowTest{
			field: "created_by", also: []string{"created_by_id", "user_id"}, values: []string{userID},
		}))
	}
	base := rule.alts
	if len(base) == 0 {
		base = [][]rowTest{nil}
		if rule.company {
			base = [][]rowTest{{{field: "company_id", values: []string{scope.CompanyID}}}}
		}
	}
	var out rowRule
	for _, have := range base {
		for _, alt := range branch {
			out.alts = append(out.alts, append(slices.Clone(have), alt...))
		}
	}
	return out
}

// BranchLimit are the branches the caller is held to for action on resource:
// limited is false when a role that covers it reaches the whole company, and a
// caller with several branch-limited roles reaches the branches of each.
func BranchLimit(ctx context.Context, resource string, action Action) (warehouseIDs []string, limited bool) {
	scope := tenant.FromContext(ctx)
	grants := scope.Grants()
	sure := true
	if len(grants) > 1 {
		grants, sure = coveringGrants(ctx, grants, scopedEntityFor(resource), action)
	}
	everywhere := false
	for _, g := range grants {
		ids, held := grantBranches(ctx, g, scope.TenantID)
		limited = limited || held
		everywhere = everywhere || !held
		for _, id := range ids {
			if !slices.Contains(warehouseIDs, id) {
				warehouseIDs = append(warehouseIDs, id)
			}
		}
	}
	switch {
	case !limited || (sure && everywhere):
		return nil, false
	case !sure:
		// No role answers for it: a limit any of them has stands.
		return nil, true
	}
	return warehouseIDs, true
}
