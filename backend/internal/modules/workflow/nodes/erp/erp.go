package erp

import (
	"errors"
	"fmt"
	"math"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// The entity nodes read and write ERP records through nodes.EntityCRUD, which
// enforces the entity API's policy for the user the run acts for. The node
// layer only decides which entity types automations may reach at all: every
// type the ERP's entity API serves (erp_catalog.gen.go), less the writes this
// package denies (erp_helpers.go).

// defaultFindLimit is the erp-find-entity page size when limit is not set. The
// ERP clamps a larger request to the entity's own maximum page size.
const defaultFindLimit = 100

// --- erp-create-entity ---

type CreateEntityNode struct{}

var createEntityType = nodes.NodeType{
	ID: "erp-create-entity", Name: "Create Entity", Type: "erp-create-entity",
	Category: nodes.CategoryERP, SideEffects: true,
	Description: "Create a new ERP entity record.", Icon: "plus",
	Tags: []string{"ERP", "Entity", "Create"},
	Inputs: []nodes.Parameter{
		{Name: "entityType", Type: "string", Description: "Entity type (e.g. Task, Product)", Required: true},
		{Name: "data", Type: "json", Description: "Entity field values", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "record", Type: "json", Description: "Created entity record"},
	},
	ConfigSchema: inputOptions(map[string][]string{"entityType": entityTypeNames(opCreate)}),
}

func (CreateEntityNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	crud, err := envCRUD(nc)
	if err != nil {
		return notWritten(err), nil
	}
	entityType, err := requireEntity(nodes.CoerceString(nc.Inputs["entityType"]), opCreate)
	if err != nil {
		return notWritten(err), nil
	}
	data, err := nodes.ObjectInput(nc.Inputs["data"], "data")
	if err != nil {
		return notWritten(err), nil
	}
	if data == nil {
		data = map[string]any{}
	}
	record, err := crud.Create(nc.Ctx, entityType, data)
	if err != nil {
		return notWritten(err), nil
	}
	return recordOutput(record), nil
}

// --- erp-update-entity ---

type UpdateEntityNode struct{}

var updateEntityType = nodes.NodeType{
	ID: "erp-update-entity", Name: "Update Entity", Type: "erp-update-entity",
	Category: nodes.CategoryERP, SideEffects: true,
	Description: "Update an existing ERP entity record. A lifecycle status (approved, posted, ...) moves only through Record Action.", Icon: "pencil",
	Tags: []string{"ERP", "Entity", "Update"},
	Inputs: []nodes.Parameter{
		{Name: "entityType", Type: "string", Description: "Entity type (e.g. Task, Product)", Required: true},
		{Name: "entityId", Type: "string", Description: "ID of the record to update", Required: true},
		{Name: "data", Type: "json", Description: "Fields to change", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "record", Type: "json", Description: "Updated entity record"},
	},
	ConfigSchema: inputOptions(map[string][]string{"entityType": entityTypeNames(opUpdate)}),
}

func (UpdateEntityNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	crud, err := envCRUD(nc)
	if err != nil {
		return notWritten(err), nil
	}
	entityID := nodes.CoerceString(nc.Inputs["entityId"])
	entityType, err := requireEntity(nodes.CoerceString(nc.Inputs["entityType"]), opUpdate)
	if err != nil {
		return notWritten(err), nil
	}
	if entityID == "" {
		return notWritten(errEntityIDRequired), nil
	}
	data, err := nodes.ObjectInput(nc.Inputs["data"], "data")
	if err != nil {
		return notWritten(err), nil
	}
	if len(data) == 0 {
		return notWritten(errors.New("data must contain at least one field to update")), nil
	}
	record, err := crud.Update(nc.Ctx, entityType, entityID, data)
	if err != nil {
		return notWritten(err), nil
	}
	return recordOutput(record), nil
}

// --- erp-find-entity ---

type FindEntityNode struct{}

var findEntityType = nodes.NodeType{
	ID: "erp-find-entity", Name: "Find Entity", Type: "erp-find-entity",
	Category:    nodes.CategoryERP,
	Description: "Get one entity by ID or list entities with filters.", Icon: "search",
	Tags: []string{"ERP", "Entity", "Find"},
	Inputs: []nodes.Parameter{
		{Name: "entityType", Type: "string", Description: "Entity type (e.g. Task, Product)", Required: true},
		{Name: "entityId", Type: "string", Description: "Optional — when set, fetches a single record"},
		{Name: "filters", Type: "json", Description: "Optional list filters when entityId is empty. Only the entity's filterable fields are accepted."},
		{Name: "limit", Type: "number", Description: "Maximum number of records to return (default 100, capped at the entity's maximum page size)"},
		{Name: "offset", Type: "number", Description: "Number of records to skip (default 0)"},
	},
	Outputs: []nodes.Parameter{
		{Name: "record", Type: "json", Description: "Single record (when entityId provided)"},
		{Name: "items", Type: "json", Description: "List results"},
		{Name: "total", Type: "number", Description: "Total matching records"},
	},
	ConfigSchema: inputOptions(map[string][]string{"entityType": entityTypeNames(opRead)}),
}

func (FindEntityNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	crud, err := envCRUD(nc)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	entityID := nodes.CoerceString(nc.Inputs["entityId"])
	entityType, err := requireEntity(nodes.CoerceString(nc.Inputs["entityType"]), opRead)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	if entityID != "" {
		record, err := crud.Get(nc.Ctx, entityType, entityID)
		if err != nil {
			return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
		}
		return recordOutput(record), nil
	}
	limit, err := pageNumber(nc.Inputs["limit"], "limit", defaultFindLimit, 1)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	offset, err := pageNumber(nc.Inputs["offset"], "offset", 0, 0)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	filters, err := nodes.ObjectInput(nc.Inputs["filters"], "filters")
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	items, total, err := crud.List(nc.Ctx, entityType, filters, limit, offset)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	if items == nil {
		items = []map[string]any{}
	}
	return nodes.NodeResult{Outputs: nodes.NormalizeOutputs(map[string]any{"items": items, "total": total})}, nil
}

// recordOutput is the result of a node that produced one ERP record. Rows
// come from the database with typed values (timestamps, counters); downstream
// nodes get them in plain JSON shape, as a reloaded run would.
// errEntityIDRequired is the failure of a write step that names no record.
var errEntityIDRequired = errors.New("entityId is required")

// notWritten is the result of a write step that failed without writing: its
// input was refused before the call, or the ERP refused the write (a failed
// write commits nothing). The step's retry setting may try it again; any
// other failure of a write step may have changed the ERP and is not retried.
func notWritten(err error) nodes.NodeResult {
	return nodes.NodeResult{Error: nodes.ErrorText(err), NotDelivered: true}
}

func recordOutput(record map[string]any) nodes.NodeResult {
	return nodes.NodeResult{Outputs: nodes.NormalizeOutputs(map[string]any{"record": record})}
}

// pageNumber reads a paging input: fallback when it is not set, an error when
// it is set to something that is not a whole number of at least minimum.
func pageNumber(raw any, name string, fallback, minimum int) (int, error) {
	if raw == nil || raw == "" {
		return fallback, nil
	}
	n, ok := nodes.ToNumber(raw)
	if !ok || n != math.Trunc(n) || n < float64(minimum) || n > math.MaxInt32 {
		return 0, fmt.Errorf("%s must be a whole number of at least %d", name, minimum)
	}
	return int(n), nil
}

// --- erp-delete-entity ---

type DeleteEntityNode struct{}

var deleteEntityType = nodes.NodeType{
	ID: "erp-delete-entity", Name: "Delete Entity", Type: "erp-delete-entity",
	Category: nodes.CategoryERP, SideEffects: true,
	Description: "Delete an ERP entity record.", Icon: "trash-2",
	Tags: []string{"ERP", "Entity", "Delete"},
	Inputs: []nodes.Parameter{
		{Name: "entityType", Type: "string", Description: "Entity type (e.g. Task, Product)", Required: true},
		{Name: "entityId", Type: "string", Description: "ID of the record to delete", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "deleted", Type: "boolean", Description: "True when the record was deleted"},
		{Name: "entityId", Type: "string", Description: "ID of the deleted record"},
	},
	ConfigSchema: inputOptions(map[string][]string{"entityType": entityTypeNames(opDelete)}),
}

func (DeleteEntityNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	crud, err := envCRUD(nc)
	if err != nil {
		return notWritten(err), nil
	}
	entityID := nodes.CoerceString(nc.Inputs["entityId"])
	entityType, err := requireEntity(nodes.CoerceString(nc.Inputs["entityType"]), opDelete)
	if err != nil {
		return notWritten(err), nil
	}
	if entityID == "" {
		return notWritten(errEntityIDRequired), nil
	}
	if err := crud.Delete(nc.Ctx, entityType, entityID); err != nil {
		return notWritten(err), nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"deleted": true, "entityId": entityID}}, nil
}

func init() {
	// receive-erp-event is registered here; the workflow event listener fires it.
	nodes.Register[ReceiveERPEventNode](receiveERPEventType)
	nodes.Register[CreateEntityNode](createEntityType)
	nodes.Register[UpdateEntityNode](updateEntityType)
	nodes.Register[FindEntityNode](findEntityType)
	nodes.Register[DeleteEntityNode](deleteEntityType)
	nodes.Register[SendNotificationNode](sendNotificationType)
	nodes.Register[CreateTaskNode](createTaskType)
	nodes.Register[ConditionNode](conditionType)
	nodes.Register[GenerateReportNode](generateReportType)
}
