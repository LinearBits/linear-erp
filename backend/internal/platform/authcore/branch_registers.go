package authcore

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// BranchRegisters finds the module that owns the registers (pos.registers).
type BranchRegisters func(ctx context.Context) (plugincaps.POSRegistersPort, error)

// branchRegisterTTL bounds how long a register moved to another branch is
// still counted in the old one: as long as the roles of a session are kept.
const branchRegisterTTL = 10 * time.Second

type branchRegisterEntry struct {
	ids      []string
	loadedAt time.Time
}

var branchRegisters = struct {
	sync.Mutex
	owner BranchRegisters
	cache map[string]branchRegisterEntry
}{cache: map[string]branchRegisterEntry{}}

// SetBranchRegisters registers how a branch's registers are found; the server
// sets it at startup.
func SetBranchRegisters(owner BranchRegisters) {
	branchRegisters.Lock()
	defer branchRegisters.Unlock()
	branchRegisters.owner = owner
	clear(branchRegisters.cache)
}

func branchRegisterOwner(ctx context.Context) plugincaps.POSRegistersPort {
	branchRegisters.Lock()
	owner := branchRegisters.owner
	branchRegisters.Unlock()
	if owner == nil {
		return nil
	}
	port, err := owner(ctx)
	if err != nil {
		return nil
	}
	return port
}

// registersIn are the company's registers in the branches. A branch whose
// registers cannot be read shows no till records rather than all of them.
func registersIn(ctx context.Context, scope tenant.Scope, warehouseIDs []string) []string {
	if len(warehouseIDs) == 0 {
		return nil
	}
	key := strings.Join(append([]string{scope.TenantID, scope.CompanyID}, warehouseIDs...), "|")
	branchRegisters.Lock()
	entry, ok := branchRegisters.cache[key]
	branchRegisters.Unlock()
	if ok && time.Since(entry.loadedAt) < branchRegisterTTL {
		return entry.ids
	}
	port := branchRegisterOwner(ctx)
	if port == nil {
		return nil
	}
	ids, err := port.RegistersIn(ctx, scope.TenantID, scope.CompanyID, warehouseIDs)
	if err != nil {
		logging.LogInfraWarning(ctx, "auth.branch_registers.lookup_failed", "auth.registersIn", "lookup", err)
		return nil
	}
	branchRegisters.Lock()
	for k, e := range branchRegisters.cache {
		if time.Since(e.loadedAt) >= branchRegisterTTL {
			delete(branchRegisters.cache, k)
		}
	}
	branchRegisters.cache[key] = branchRegisterEntry{ids: ids, loadedAt: time.Now()}
	branchRegisters.Unlock()
	return ids
}

// RegisterBranch is the branch a register of the company stands in; known is
// false when it cannot be told.
func RegisterBranch(ctx context.Context, tenantID, companyID, registerID string) (warehouseID string, known bool) {
	if strings.TrimSpace(registerID) == "" {
		return "", false
	}
	port := branchRegisterOwner(ctx)
	if port == nil {
		return "", false
	}
	warehouseID, found, err := port.RegisterWarehouse(ctx, tenantID, companyID, registerID)
	if err != nil {
		logging.LogInfraWarning(ctx, "auth.register_branch.lookup_failed", "auth.RegisterBranch", "lookup", err)
		return "", false
	}
	return warehouseID, found
}

// GrantsAtRegister are the roles that count at a register: a role limited to
// some branches does not reach a till in another. When the register's branch
// cannot be told, only the roles that cover the whole company count.
func GrantsAtRegister(ctx context.Context, tenantID, companyID, registerID string, grants []tenant.RoleGrant) []tenant.RoleGrant {
	if strings.TrimSpace(registerID) == "" || !slices.ContainsFunc(grants, func(g tenant.RoleGrant) bool { return len(g.WarehouseIDs) > 0 }) {
		return grants
	}
	warehouseID, _ := RegisterBranch(ctx, tenantID, companyID, registerID)
	return slices.DeleteFunc(slices.Clone(grants), func(g tenant.RoleGrant) bool {
		return len(g.WarehouseIDs) > 0 && (warehouseID == "" || !slices.Contains(g.WarehouseIDs, warehouseID))
	})
}
