package erp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func envCRUD(nc nodes.NodeContext) (nodes.EntityCRUD, error) {
	env, ok := nc.Env.(nodes.Env)
	if !ok || env.CRUD == nil {
		return nil, fmt.Errorf("entity CRUD service is not configured")
	}
	return env.CRUD, nil
}

// entityOp is what an entity node does to a record of an entity type.
type entityOp string

const (
	opRead   entityOp = "read"
	opCreate entityOp = "create"
	opUpdate entityOp = "update"
	opDelete entityOp = "delete"
)

// entityWrites are the writes an entity node may make to an entity type.
type entityWrites struct{ create, update, delete bool }

func (w entityWrites) allows(op entityOp) bool {
	switch op {
	case opRead:
		return true
	case opCreate:
		return w.create
	case opUpdate:
		return w.update
	case opDelete:
		return w.delete
	}
	return false
}

var (
	noWrites  = entityWrites{}
	allWrites = entityWrites{create: true, update: true, delete: true}
)

// erpEntity is one entity type the ERP's entity API serves, as the module
// that owns it declares it (erp_catalog.gen.go lists them).
type erpEntity struct {
	// Type is the entity name as the ERP's CRUD service spells it (and stamps
	// it on record events): PurchaseOrder, FiscalPeriod.
	Type string
	// Module is the id of the plugin that declares the entity.
	Module string
	// ReadOnly: the entity API serves reads only; the module's own functions
	// make every write.
	ReadOnly bool
}

// erpLifecycle is one lifecycle function a module registers over an entity
// type (functions.Lifecycle); erp_catalog.gen.go lists them.
type erpLifecycle struct {
	Function string
	Entity   string
	// Verb is the action as erp-record-action offers it; empty when Actions
	// names several, told apart by the payload field ActionKey.
	Verb           string
	IDKey          string
	ReasonKey      string
	ReasonRequired bool
	ActionKey      string
	Actions        []string
}

// deniedWrites are the entity types an automation must never write, whatever
// the user's permission: a record a workflow may read but not create, change
// or delete through a generic save, with the reason shown to the author.
// The ERP's own flows (sign-in, approval decisions, posting, payroll, the
// till) make those writes.
var deniedWrites = map[string]string{
	// Journals and their lines are posted by finance (postJournal) and
	// reversed, never edited.
	"JournalEntry":      "journal entries are posted and reversed by finance actions",
	"TransactionLedger": "ledger postings belong to their journal entry",
	// Payroll runs are calculated, submitted, approved and paid by payroll
	// actions; payslips are what a run produced.
	"PayrollRun": "payroll runs move only through payroll actions",
	"Payslip":    "payslips are produced by their payroll run",
	// Approval requests are decided in the inbox or by a record action.
	"ApprovalWorkflow": "approval requests are decided, not edited",
	// Sales are rung up at the till: checkout owns stock, payments and
	// journals.
	"Sale":     "sales are rung up at the till",
	"SaleItem": "sale lines are rung up at the till",
	"Return":   "returns are taken at the till",
}

// deniedWriteModules are the plugins whose entities an automation must never
// write: accounts, roles, sessions and credentials; and the workflow module's
// own records, which the studio and the engine write.
var deniedWriteModules = map[string]string{
	"auth":     "accounts, roles and sessions are managed by the ERP's own sign-in flows",
	"workflow": "workflows, runs and templates are written by the studio and the engine",
}

// announcedAccounts are the account records of deniedWriteModules whose changes
// the ERP announces. Sessions, preferences and the permissions behind a role are
// not among them.
var announcedAccounts = map[string]bool{"Role": true, "User": true, "UserRole": true}

// recordTriggerExclusions are the entity types the generic record trigger is
// not offered for: the ERP's own plumbing, written by jobs and middleware
// rather than by anyone's work.
var recordTriggerExclusions = func() map[string]bool {
	out := map[string]bool{}
	for _, name := range []string{"AuditLog", "IdempotencyRecord", "EntityRevisions", "TemplatePartial",
		"TenantModule", "Module", "WebhookDeliveryQueue", "WebhookLog"} {
		out[entitypolicy.NormalizeEntity(name)] = true
	}
	return out
}()

// refusedWrites are single writes the owning service refuses from every
// generic save although the entity is writable, so a node never offers a
// write that fails every time. The entity's hooks are the authority; this
// map only keeps the picker honest.
var refusedWrites = map[string]entityWrites{
	// Goods receipts record batches and the stock ledger keeps them; a save
	// may only change a batch's expiry date.
	"Batch": {update: true},
	// Creating an adjustment posts it; a posted adjustment is corrected by a
	// new one and never deleted.
	"StockAdjustment": {create: true, update: true},
	// A transfer is created with its lines by the ERP's createStockTransfer.
	"StockTransfer": {update: true, delete: true},
}

// entityTypes are the ERP entities workflow entity nodes may read, and the
// writes a node may make to each: every entity type the entity API serves,
// written unless the ERP marks it read-only, this package denies writing it
// (deniedWrites, deniedWriteModules) or the owning service refuses the write
// from every generic save (refusedWrites). The ERP still decides each single
// call: the user's permission, the record's company, its status, the fields
// that may change.
var entityTypes = buildEntityTypes()

// entityByKey finds a catalog entity by any spelling of its name.
var entityByKey = func() map[string]erpEntity {
	out := make(map[string]erpEntity, len(erpEntities))
	for _, entity := range erpEntities {
		out[entitypolicy.NormalizeEntity(entity.Type)] = entity
	}
	return out
}()

func buildEntityTypes() map[string]entityWrites {
	out := make(map[string]entityWrites, len(erpEntities))
	for _, entity := range erpEntities {
		writes := allWrites
		if _, denied := WriteDenial(entity.Type); denied || entity.ReadOnly {
			writes = noWrites
		} else if refused, ok := refusedWrites[entity.Type]; ok {
			writes = refused
		}
		out[entity.Type] = writes
	}
	return out
}

// WriteDenial reports whether this package denies every write to the entity
// type, and why.
func WriteDenial(entityType string) (reason string, denied bool) {
	entity, ok := entityByKey[entitypolicy.NormalizeEntity(entityType)]
	if !ok {
		return "", false
	}
	if reason, ok := deniedWrites[entity.Type]; ok {
		return reason, true
	}
	if reason, ok := deniedWriteModules[entity.Module]; ok {
		return reason, true
	}
	return "", false
}

// EntityTypeInfo describes one entity type the entity nodes accept.
type EntityTypeInfo struct {
	Type      string `json:"type"`
	Module    string `json:"module"`
	Readable  bool   `json:"readable"`
	Creatable bool   `json:"creatable"`
	Updatable bool   `json:"updatable"`
	Deletable bool   `json:"deletable"`
}

// EntityTypes lists every entity type the entity nodes accept, sorted by name,
// with the module that owns it and what a node may do to it. The user the run
// acts for still needs the matching ERP permission.
func EntityTypes() []EntityTypeInfo {
	out := make([]EntityTypeInfo, 0, len(erpEntities))
	for _, entity := range erpEntities {
		writes := entityTypes[entity.Type]
		out = append(out, EntityTypeInfo{
			Type: entity.Type, Module: entity.Module, Readable: true,
			Creatable: writes.create, Updatable: writes.update, Deletable: writes.delete,
		})
	}
	slices.SortFunc(out, func(a, b EntityTypeInfo) int { return strings.Compare(a.Type, b.Type) })
	return out
}

// RecordTriggerEntityTypes lists, sorted by name, every entity type the
// generic record trigger (entity.created, entity.updated,
// entity.status_changed) can be narrowed to: every record of the ERP, since a
// write through the entity API, through a module's CRUD service or through a
// lifecycle action publishes a record event; less the plumbing, the account
// records nobody announces and the workflow records, which have named events of
// their own (workflow.run.*).
func RecordTriggerEntityTypes() []string {
	var out []string
	for _, entity := range erpEntities {
		if recordTriggerExclusions[entitypolicy.NormalizeEntity(entity.Type)] ||
			deniedWriteModules[entity.Module] != "" && !announcedAccounts[entity.Type] {
			continue
		}
		out = append(out, entity.Type)
	}
	slices.Sort(out)
	return out
}

// canonicalEntityType is the catalog spelling of an entity type named in any
// case, or "" when the catalog has no such entity.
func canonicalEntityType(entityType string) string {
	return entityByKey[entitypolicy.NormalizeEntity(entityType)].Type
}

// entityTypeNames returns the entity types a node may apply op to, sorted by
// name.
func entityTypeNames(op entityOp) []string {
	var names []string
	for name, writes := range entityTypes {
		if writes.allows(op) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// requireEntity refuses an entity type the nodes do not accept, or one a node
// may not apply op to, and returns the catalog spelling of the type.
func requireEntity(entityType string, op entityOp) (string, error) {
	if strings.TrimSpace(entityType) == "" {
		return "", fmt.Errorf("entityType is required")
	}
	canonical := canonicalEntityType(entityType)
	if canonical == "" {
		return "", fmt.Errorf("entity type %q is not available to workflows; use one of: %s",
			entityType, strings.Join(entityTypeNames(opRead), ", "))
	}
	writes := entityTypes[canonical]
	if writes.allows(op) {
		return canonical, nil
	}
	if reason, denied := WriteDenial(canonical); denied {
		return "", fmt.Errorf("%s records cannot be %sd by a workflow: %s", canonical, op, reason)
	}
	if entity := entityByKey[entitypolicy.NormalizeEntity(canonical)]; entity.ReadOnly {
		return "", fmt.Errorf("%s records cannot be %sd by an entity node: the ERP accepts no generic write to them, only its own actions", canonical, op)
	}
	var allowed []string
	for _, candidate := range []entityOp{opRead, opCreate, opUpdate, opDelete} {
		if writes.allows(candidate) {
			allowed = append(allowed, string(candidate))
		}
	}
	return "", fmt.Errorf("%s records cannot be %sd by an entity node: the ERP does not accept that from a generic save (an entity node may: %s)",
		canonical, op, strings.Join(allowed, ", "))
}

// ERP functions the report and receipt nodes call. Record actions name
// theirs in recordActions.
const (
	fnSalesAnalytics     = "getSalesAnalytics"
	fnLowStockItems      = "getLowStockItems"
	fnInventoryValuation = "getInventoryValuation"
	fnEmailSaleReceipt   = "emailSaleReceipt"
)

// Functions lists every ERP function a node of this package calls, sorted by
// name. The ERP must register each one with a permission policy: a node whose
// function is missing or has no policy fails on every run.
func Functions() []string {
	names := []string{fnSalesAnalytics, fnLowStockItems, fnInventoryValuation, fnEmailSaleReceipt}
	for _, actions := range recordActions {
		for _, action := range actions {
			if action.function != "" {
				names = append(names, action.function)
			}
			if action.decision != "" {
				names = append(names, fnDecideApproval)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// inputOptions is the config schema of a node whose inputs take one value out
// of a fixed list: a JSON-schema object with an enum per listed input. The
// studio builds its select options from it.
func inputOptions(options map[string][]string) map[string]any {
	properties := make(map[string]any, len(options))
	for input, values := range options {
		enum := make([]any, len(values))
		for i, value := range values {
			enum[i] = value
		}
		properties[input] = map[string]any{"type": "string", "enum": enum}
	}
	return map[string]any{"type": "object", "properties": properties}
}
