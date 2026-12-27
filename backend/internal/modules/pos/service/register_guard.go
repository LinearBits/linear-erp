package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos/registerprov"
	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type registerDomainWriteKey struct{}

func withRegisterDomainWrite(ctx context.Context) context.Context {
	return crud.WithModuleWrite(context.WithValue(ctx, registerDomainWriteKey{}, true))
}

func registerDomainWrite(ctx context.Context) bool {
	ok, _ := ctx.Value(registerDomainWriteKey{}).(bool)
	return ok
}

// registerDrawerFields are written by open and close. A catalog save may
// change the register's name, warehouse, and default opening amount.
var registerDrawerFields = []string{
	"status", "current_balance",
	"opened_at", "opened_by", "closed_at", "closed_by",
	"is_locked", "locked_at", "locked_by",
}

// newRegisterService keeps a register's catalog fields editable and leaves
// its status and drawer balance to open and close. A register with an open
// cashier session cannot be archived.
func newRegisterService(deps pluginkit.ServiceDeps, sessions *crud.CompositeService) *crud.BaseService[types.Register] {
	cfg := crud.RevisionedEntityConfigFor("Register", "pos")
	tills := registerprov.New(deps.DB)
	var svc *crud.BaseService[types.Register]
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := normalizeRegisterCreate(ctx, data); err != nil {
			return err
		}
		return assignRegisterNumber(ctx, svc, data)
	}
	cfg.AfterCreate = func(ctx context.Context, data map[string]any) error {
		return admitRegister(ctx, tills, data)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := normalizeRegisterUpdate(ctx, id, data); err != nil {
			return err
		}
		if active, ok := data["is_active"].(bool); !ok || !active {
			return nil
		}
		stored, err := svc.Get(ctx, id)
		if err != nil {
			return err
		}
		if stored["is_active"] != false || rowIsArchived(stored) {
			return nil
		}
		return admitRegister(ctx, tills, map[string]any{"id": id, "company_id": stored["company_id"]})
	}
	cfg.AfterLifecycle = func(ctx context.Context, id, action string, row map[string]any) error {
		if action == crud.LifecycleRestore {
			return admitRegister(ctx, tills, row)
		}
		if action != crud.LifecycleArchive {
			return nil
		}
		open, _, err := sessions.List(ctx, map[string]any{"register_id": id, "status": sessionStatusOpen}, 1, 0)
		if err != nil {
			return err
		}
		if len(open) > 0 {
			return apperr.Conflict("an open register cannot be retired; close its session first")
		}
		return nil
	}
	svc = crud.NewBaseServiceFromDeps[types.Register](cfg, deps)
	return svc
}

// admitRegister refuses a register that is added or brought back when the
// workspace's plan covers no more tills.
func admitRegister(ctx context.Context, tills entitlements.TillCounter, row map[string]any) error {
	if row["is_active"] == false {
		return nil
	}
	scope := tenant.FromContext(ctx)
	companyID := cmp.Or(strings.TrimSpace(conv.StringifyID(row["company_id"])), scope.CompanyID)
	return entitlements.AdmitTill(ctx, scope.TenantID, companyID, conv.StringifyID(row["id"]), tills)
}

// registerNumberListLimit bounds the numbering scan; a company runs a handful of tills.
const registerNumberListLimit = 1000

// registerNumberSeries is the company's document sequence for register numbers.
const registerNumberSeries = "register"

// assignRegisterNumber gives a register created without a number the next one
// in the company's REG-01, REG-02, ... sequence (archived registers keep
// theirs), and uses it as the code when none is given. In the create
// transaction the number comes from the company's register sequence, never
// below the first one free among its registers: two registers created at once
// serialise on the sequence row, and the later one retries.
func assignRegisterNumber(ctx context.Context, svc *crud.BaseService[types.Register], data map[string]any) error {
	if data == nil || svc == nil {
		return nil
	}
	number := strings.TrimSpace(crud.Stringify(data["register_number"]))
	if number == "" {
		filters := map[string]any{"include_archived": true}
		if companyID := strings.TrimSpace(crud.Stringify(data["company_id"])); companyID != "" {
			filters["company_id"] = companyID
		}
		rows, _, err := svc.List(ctx, filters, registerNumberListLimit, 0)
		if err != nil {
			return err
		}
		next := len(rows) + 1
		for _, row := range rows {
			for _, key := range []string{"register_number", "code"} {
				if n, ok := registerSequence(crud.Stringify(row[key])); ok && n >= next {
					next = n + 1
				}
			}
		}
		if db.TxFromContext(ctx) != nil {
			scope, err := tenant.ResolveFromPayload(ctx, data)
			if err != nil {
				return err
			}
			allocated, err := docnumber.NextFrom(ctx, nil, scope.TenantID, scope.CompanyID, registerNumberSeries, int64(next))
			if err != nil {
				return err
			}
			next = int(allocated)
		}
		number = fmt.Sprintf("REG-%02d", next)
		data["register_number"] = number
	}
	if strings.TrimSpace(crud.Stringify(data["code"])) == "" {
		data["code"] = number
	}
	return nil
}

// registerSequence reads the n of a REG-n register number.
func registerSequence(number string) (int, bool) {
	digits, ok := strings.CutPrefix(strings.ToUpper(strings.TrimSpace(number)), "REG-")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil && n > 0
}

func normalizeRegisterCreate(ctx context.Context, data map[string]any) error {
	if registerDomainWrite(ctx) || data == nil {
		return nil
	}
	stripRegisterDrawerFields(data)
	data["status"] = "closed"
	if err := checkRegisterDevices(data); err != nil {
		return err
	}
	return checkRegisterOpeningBalance(data)
}

func normalizeRegisterUpdate(ctx context.Context, _ string, data map[string]any) error {
	if registerDomainWrite(ctx) || data == nil {
		return nil
	}
	stripRegisterDrawerFields(data)
	if err := checkRegisterDevices(data); err != nil {
		return err
	}
	return checkRegisterOpeningBalance(data)
}

// checkRegisterOpeningBalance refuses a default opening float that a session
// open would refuse: negative, not finite, or wider than numeric(14,4).
func checkRegisterOpeningBalance(data map[string]any) error {
	raw, ok := data["opening_balance"]
	if !ok || raw == nil {
		return nil
	}
	amount, ok := conv.AsFloat64(raw)
	if !ok || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return apperr.Validation("opening_balance must be a number")
	}
	if amount < 0 {
		return apperr.Validation("opening_balance cannot be negative")
	}
	if !validate.NumericFitsScale(amount, 10, 4) {
		return apperr.Validation("opening_balance must have at most four decimal places and fit numeric(14,4)")
	}
	return nil
}

func stripRegisterDrawerFields(data map[string]any) {
	for _, key := range registerDrawerFields {
		delete(data, key)
	}
}
