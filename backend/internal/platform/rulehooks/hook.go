// Package rulehooks puts a company's own rules in front of every record change
// and every action of the ERP. A rule is a decision table or tree the company
// publishes under the key of a hook: record.<type>.<moment> for a change of a
// record, action.<function> for a named function. The writes and calls
// themselves ask the Judge, so a rule reaches every module without the module
// knowing of it, and one that is published, changed or turned off counts from
// the next change on.
//
// A hook without a live rule costs one lookup in memory.
package rulehooks

import (
	"regexp"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

// Moment is a point in a record's life a rule can decide on.
type Moment string

const (
	// Create is a new record, however it is made.
	Create Moment = "create"
	// Update is an edit of a record: a screen, the API, an import, a workflow.
	// A move of the status alone is not one, and neither is what a module
	// writes on a record as part of an action of its own; put the rule on
	// Status, or on the action.
	Update Moment = "update"
	// Status is a move to another status, however it happens.
	Status  Moment = "status"
	Archive Moment = "archive"
	Restore Moment = "restore"
	Void    Moment = "void"
	Delete  Moment = "delete"
)

// Moments lists every moment in the order the screens show them.
func Moments() []Moment {
	return []Moment{Create, Update, Status, Archive, Restore, Void, Delete}
}

const (
	// RecordPrefix starts the key of every rule on a record.
	RecordPrefix = "record."
	// ActionPrefix starts the key of every rule on an action.
	ActionPrefix = "action."
)

// Hook is one place a company can put a rule of its own.
type Hook struct {
	// Entity is the normalized record type of a record hook.
	Entity string
	Moment Moment
	// Function is the function an action hook stands before.
	Function string
}

// Record is the hook on a moment of a record type.
func Record(entity string, moment Moment) Hook {
	return Hook{Entity: entitypolicy.NormalizeEntity(entity), Moment: moment}
}

// Action is the hook before a named function.
func Action(function string) Hook { return Hook{Function: function} }

// Key is the rule key of the hook.
func (h Hook) Key() string {
	if h.Function != "" {
		return ActionPrefix + h.Function
	}
	return RecordPrefix + h.Entity + "." + string(h.Moment)
}

var (
	entityName   = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	functionName = regexp.MustCompile(`^[a-z][A-Za-z0-9_]*$`)
)

// When says in words where the hook stands: "When a sales order is created",
// "Before a sales order is approved", "Before “POS checkout”". entity is the
// record type as it is spelled for people ("SalesOrder"), "" to use the hook's
// own.
func (h Hook) When(entity string) string {
	if h.Function != "" {
		return before(h.Function)
	}
	if entity == "" {
		entity = recordfields.Spelled(h.Entity)
	}
	record := recordfields.Noun(entity)
	switch h.Moment {
	case Create:
		return "When " + record + " is created"
	case Update:
		return "When " + record + " is changed"
	case Status:
		return "When " + record + " changes status"
	case Archive:
		return "When " + record + " is archived"
	case Restore:
		return "When " + record + " is brought back from the archive"
	case Void:
		return "When " + record + " is voided"
	case Delete:
		return "When " + record + " is deleted"
	}
	return h.Key()
}

// Parse reads a rule key, false when it is not the key of a hook a company can
// use. It does not say whether the record type or the function exists.
func Parse(key string) (Hook, bool) {
	if function, ok := strings.CutPrefix(key, ActionPrefix); ok {
		return Hook{Function: function}, functionName.MatchString(function) && !closedActions[function]
	}
	rest, ok := strings.CutPrefix(key, RecordPrefix)
	if !ok {
		return Hook{}, false
	}
	entity, moment, ok := strings.Cut(rest, ".")
	if !ok || !entityName.MatchString(entity) || closed[entity] || !slices.Contains(Moments(), Moment(moment)) {
		return Hook{}, false
	}
	return Hook{Entity: entity, Moment: Moment(moment)}, true
}

// Is reports whether key is the key of a hook.
func Is(key string) bool {
	_, ok := Parse(key)
	return ok
}

// closed are the record types no rule of a company can stand before: what the
// rules themselves are made of, what the server keeps about its own work, and
// the sign-ins. A rule on one of these could keep people from undoing it, or
// break the record of what happened.
var closed = map[string]bool{
	"workflow": true, "workflowexecution": true, "workflowtemplate": true, "decisiontable": true,
	"platformlogictemplate": true, "platformworkflowtemplate": true,
	"tenantlogictemplate": true, "tenantworkflowtemplate": true,
	"auditlog": true, "entityrevisions": true, "idempotencyrecord": true, "importhistory": true,
	"module": true, "tenantmodule": true, "tenant": true, "companysettings": true, "systemsetting": true,
	"usersession": true, "userpreference": true, "role": true, "rolepermission": true, "roletemplate": true,
	"webhook": true, "webhookdeliveryqueue": true, "webhooklog": true, "notification": true,
	"serverlessfunction": true,
	// The ledgers follow from a document that was decided on already.
	"stockmovement": true, "stocklevel": true, "transactionledger": true, "taxentry": true,
	"loyaltyledger": true, "giftcardtransaction": true, "customertransaction": true, "cashierledger": true,
	"depreciationentry": true, "endofdaysnapshot": true, "pricehistory": true,
	"payrollleaveday": true, "payrollpaidday": true, "employeeloanentry": true, "leavebalance": true,
	// Lines only their module writes are announced with their document.
	"saleitem": true, "stockcountitem": true, "stocktransferitem": true, "poskitchenticketitem": true,
	"payslipline": true, "finalsettlementline": true,
}

// closedActions are the functions no rule of a company can stand before, for
// the same reason: signing in and out, passwords and codes, setting a workspace
// up, and the switches the rules and the modules themselves are turned with.
var closedActions = map[string]bool{
	"acceptInvitation": true, "requestPasswordReset": true, "resendVerificationEmail": true,
	"resetPasswordWithToken": true, "sendPasswordResetEmail": true, "resetUserPassword": true,
	"resetUserMFA": true, "verifyEmail": true, "revokeUserSessions": true, "trackSession": true,
	"changeEmployeePIN": true, "setupAdmin": true, "provisionNewTenant": true,
	"assignSuperAdmin": true, "assignTenantAdmin": true,
	"createCustomRole": true, "updateCustomRolePermissions": true, "deleteCustomRole": true,
	"setWorkflowRuleSwitches": true, "executeWorkflow": true, "saveModuleSettings": true,
	// The platform's own work on workspaces, and the server's own switches.
	"platformDeleteTenant": true, "platformHoldWorkspaceErasure": true, "platformRestoreTenant": true,
	"platformRunJob": true, "platformSavePlan": true, "platformSetTenantActive": true,
	"module_background_start": true, "module_shutdown": true,
}

// OpenAction reports whether a company can put a rule before a function.
func OpenAction(function string) bool {
	return functionName.MatchString(function) && !closedActions[function]
}

// Open reports whether a company can put a rule on a record type.
func Open(entity string) bool {
	key := entitypolicy.NormalizeEntity(entity)
	def, ok := entityregistry.Get(key)
	return ok && !def.Internal && !closed[key]
}

// MomentsOf lists the moments of a record type a rule can stand before, none
// for a type that takes no rule. A read-only type is written by its module
// alone, which announces the new record and the moves of its status.
func MomentsOf(entity string) []Moment {
	def, ok := entityregistry.Get(entity)
	if !ok || !Open(entity) {
		return nil
	}
	moments := []Moment{Create}
	if !def.ReadOnly {
		moments = append(moments, Update)
	}
	moments = append(moments, Status)
	if entitypolicy.IsArchivable(entity) {
		moments = append(moments, Archive, Restore)
	}
	if entitypolicy.IsVoidable(entity) {
		moments = append(moments, Void)
	}
	if !def.ReadOnly {
		moments = append(moments, Delete)
	}
	return moments
}
