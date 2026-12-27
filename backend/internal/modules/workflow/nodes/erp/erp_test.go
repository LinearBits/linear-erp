package erp

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubCRUD struct {
	created       map[string]any
	updated       map[string]any
	getRecord     map[string]any
	gotEntity     string
	deletedEntity string
	deletedID     string
	listFn        func(context.Context, string, map[string]any, int, int) ([]map[string]any, int, error)
}

func (s *stubCRUD) Create(_ context.Context, entityType string, data map[string]any) (map[string]any, error) {
	s.created = map[string]any{"entityType": entityType, "data": data}
	return s.created, nil
}
func (s *stubCRUD) Update(_ context.Context, entityType string, id string, data map[string]any) (map[string]any, error) {
	s.updated = map[string]any{"entityType": entityType, "id": id, "data": data}
	return s.updated, nil
}
func (s *stubCRUD) Get(_ context.Context, entityType string, id string) (map[string]any, error) {
	s.gotEntity = entityType
	if s.getRecord != nil {
		return s.getRecord, nil
	}
	return map[string]any{"entityType": entityType, "id": id}, nil
}
func (s *stubCRUD) List(ctx context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
	if s.listFn != nil {
		return s.listFn(ctx, entityType, filters, limit, offset)
	}
	return nil, 0, nil
}
func (s *stubCRUD) Delete(_ context.Context, entityType string, id string) error {
	s.deletedEntity = entityType
	s.deletedID = id
	return nil
}

// touched reports whether a write reached the stub.
func (s *stubCRUD) touched() bool {
	return s.created != nil || s.updated != nil || s.deletedEntity != ""
}

func TestResolveEventName(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"stock.low", string(events.StockLow)},
		{"sale.created", string(events.SaleCreated)},
		{" order.created ", string(events.OrderCreated)},
		{"expense.submitted", string(events.ExpenseSubmitted)},
		{"return.completed", string(events.ReturnCompleted)},
		{"rma.approved", string(events.RmaApproved)},
		{"employee.hired", string(events.EmployeeHired)},
		{"leave.requested", string(events.LeaveRequested)},
		{"unknown_event", ""},
		{"", ""},
		{"low_stock", ""},
		{"sale_completed", ""},
	}
	for _, tc := range tests {
		if got := ResolveEventName(tc.in); got != tc.want {
			t.Fatalf("ResolveEventName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEventMatches(t *testing.T) {
	if !EventMatches("stock.low", events.StockLow) {
		t.Fatal("expected stock.low to match stock.low")
	}
	if EventMatches("sale.created", events.StockLow) {
		t.Fatal("sale.created should not match stock.low")
	}
	if !EventMatches("expense.submitted", events.ExpenseSubmitted) {
		t.Fatal("expected expense.submitted to match expense.submitted")
	}
	if EventMatches("order.created", events.RFQAwarded) {
		t.Fatal("order.created should not match rfq.awarded")
	}
	if EventMatches("auth.refresh.succeeded", events.AuthRefreshSucceeded) {
		t.Fatal("an event outside the catalog must not match, even its own type")
	}
	if EventMatches("low_stock", events.StockLow) {
		t.Fatal("legacy low_stock alias should not match")
	}
}

func TestCreateTaskNode(t *testing.T) {
	stub := &stubCRUD{}
	env := nodes.Env{CRUD: stub}
	nc := nodes.NodeContext{
		Ctx:    context.Background(),
		Inputs: map[string]any{"title": "Reorder stock", "priority": "high"},
		Env:    env,
	}
	node := CreateTaskNode{}
	res, err := node.Execute(nc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if stub.created == nil {
		t.Fatal("expected create to be called")
	}
	// The task board has the columns todo, in_progress, review and completed:
	// a task in any other status shows up on none of them.
	if data := stub.created["data"].(map[string]any); data["status"] != "todo" || data["priority"] != "high" {
		t.Fatalf("task create = %#v, want status todo and priority high", data)
	}
}

func TestCreateEntityNode(t *testing.T) {
	stub := &stubCRUD{}
	res, err := CreateEntityNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: nodes.Env{CRUD: stub},
		Inputs: map[string]any{
			"entityType": "Product",
			"data":       map[string]any{"name": "Widget"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if stub.created["entityType"] != "Product" {
		t.Fatalf("created = %#v", stub.created)
	}
}

// The entity nodes refuse names no module declares and every write to the
// entities automations must not write, and read every type they accept.
func TestEntityNodesAcceptOnlyExistingEntityTypes(t *testing.T) {
	for _, gone := range []string{"Unicorn", "PosSessionX", "CreditNoteLineItemX"} {
		stub := &stubCRUD{}
		for _, op := range []entityOp{opRead, opCreate, opUpdate, opDelete} {
			if msg := runEntityNode(t, op, stub, gone).Error; !strings.Contains(msg, "not available to workflows") {
				t.Fatalf("%s %s must be refused, got %q", op, gone, msg)
			}
		}
		if stub.touched() {
			t.Fatalf("a refused entity type must not reach the ERP, %s did", gone)
		}
	}
	for _, denied := range []string{"User", "JournalEntry", "PayrollRun", "Sale", "ApprovalWorkflow"} {
		if _, ok := entityTypes[denied]; !ok {
			t.Fatalf("%s must be in the catalog to be denied", denied)
		}
		if msg := runEntityNode(t, opRead, &stubCRUD{}, denied).Error; msg != "" {
			t.Fatalf("%s must be readable, got %q", denied, msg)
		}
		for _, op := range []entityOp{opCreate, opUpdate, opDelete} {
			stub := &stubCRUD{}
			msg := runEntityNode(t, op, stub, denied).Error
			if !strings.Contains(msg, denied+" records cannot be "+string(op)+"d by a workflow: ") {
				t.Fatalf("%s %s must be refused with its reason, got %q", op, denied, msg)
			}
			if stub.touched() {
				t.Fatalf("a denied %s of %s must not reach the ERP", op, denied)
			}
		}
	}
	for _, info := range EntityTypes() {
		if msg := runEntityNode(t, opRead, &stubCRUD{}, info.Type).Error; msg != "" || !info.Readable {
			t.Fatalf("%s must be readable, got %q", info.Type, msg)
		}
	}
}

// The entity nodes accept an entity type in any spelling and call the ERP
// with the catalog's own, which record events carry.
func TestEntityNodesCanonicalizeTheEntityType(t *testing.T) {
	stub := &stubCRUD{getRecord: map[string]any{"id": "x"}}
	if res := runEntityNode(t, opRead, stub, "purchase_order"); res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if stub.gotEntity != "PurchaseOrder" {
		t.Fatalf("the ERP must be called with the catalog spelling, got %q", stub.gotEntity)
	}
}

// The contract the studio builds its entity pickers from: every entity type
// the ERP's entity API serves is readable; it is writable unless the ERP
// marks it read-only, this package denies writing it, or the owning service
// refuses the write from every generic save (refusedWrites). Offering a
// refused write would be a node that fails on every run.
func TestEntityTypesOfferOnlyWritesTheERPAccepts(t *testing.T) {
	if len(erpEntities) < 50 {
		t.Fatalf("the catalog lists %d entity types; regenerate erp_catalog.gen.go", len(erpEntities))
	}
	const yes, no = true, false
	known := map[string]EntityTypeInfo{
		"Batch":           {"Batch", "inventory", yes, no, yes, no},
		"CashierSession":  {"CashierSession", "pos", yes, no, no, no},
		"Product":         {"Product", "catalog", yes, yes, yes, yes},
		"Sale":            {"Sale", "sales", yes, no, no, no},
		"StockAdjustment": {"StockAdjustment", "inventory", yes, yes, yes, no},
		"StockTransfer":   {"StockTransfer", "inventory", yes, no, yes, yes},
		"Timesheet":       {"Timesheet", "timesheets", yes, yes, yes, yes},
		"User":            {"User", "auth", yes, no, no, no},
	}
	seen := map[string]bool{}
	for _, info := range EntityTypes() {
		seen[info.Type] = true
		if want, ok := known[info.Type]; ok && info != want {
			t.Errorf("EntityTypes() lists %+v, want %+v", info, want)
		}
		entity := entityByKey[entitypolicy.NormalizeEntity(info.Type)]
		_, denied := WriteDenial(info.Type)
		writable := info.Creatable || info.Updatable || info.Deletable
		if (entity.ReadOnly || denied) && writable {
			t.Errorf("%s is read-only or denied, yet offered for writing: %+v", info.Type, info)
		}
		if !entity.ReadOnly && !denied && !writable {
			t.Errorf("%s is writable in the ERP, yet offered no write: %+v", info.Type, info)
		}
	}
	for name := range known {
		if !seen[name] {
			t.Errorf("EntityTypes() does not list %s", name)
		}
	}
	for name := range refusedWrites {
		if _, ok := entityTypes[name]; !ok {
			t.Errorf("refusedWrites names %s, which the catalog does not have", name)
		}
	}
	for name := range deniedWrites {
		if _, ok := entityTypes[name]; !ok {
			t.Errorf("deniedWrites names %s, which the catalog does not have", name)
		}
	}

	schemas := map[entityOp]map[string]any{
		opRead: findEntityType.ConfigSchema, opCreate: createEntityType.ConfigSchema,
		opUpdate: updateEntityType.ConfigSchema, opDelete: deleteEntityType.ConfigSchema,
	}
	for _, info := range EntityTypes() {
		for op, offered := range map[entityOp]bool{
			opRead: info.Readable, opCreate: info.Creatable, opUpdate: info.Updatable, opDelete: info.Deletable,
		} {
			enum := schemas[op]["properties"].(map[string]any)["entityType"].(map[string]any)["enum"].([]any)
			if slices.Contains(enum, any(info.Type)) != offered {
				t.Errorf("the %s node's entityType options must list %s exactly when it is offered (%v)", op, info.Type, offered)
			}
			stub := &stubCRUD{}
			res := runEntityNode(t, op, stub, info.Type)
			if offered {
				if res.Error != "" || (op != opRead && !stub.touched()) {
					t.Errorf("%s %s is offered and must reach the ERP, got %q", op, info.Type, res.Error)
				}
				continue
			}
			if !strings.Contains(res.Error, info.Type+" records cannot be "+string(op)+"d by ") {
				t.Errorf("%s %s must be refused by the node, got %q", op, info.Type, res.Error)
			}
			if stub.touched() {
				t.Errorf("a refused %s of %s must not reach the ERP", op, info.Type)
			}
		}
	}
}

// Every entity written through a CRUD service publishes record events, so
// the generic record trigger can be narrowed to it; the list is sorted and
// made of accepted types.
func TestRecordTriggerEntityTypesAreTheEventPublishingEntities(t *testing.T) {
	types := RecordTriggerEntityTypes()
	if !slices.IsSorted(types) {
		t.Fatalf("RecordTriggerEntityTypes() must be sorted, got %v", types)
	}
	for _, want := range []string{"Brand", "Department", "UnitOfMeasure", "Sale", "CashierSession", "Timesheet", "User", "UserRole", "Role"} {
		if !slices.Contains(types, want) {
			t.Errorf("RecordTriggerEntityTypes() does not list %s", want)
		}
	}
	for _, silent := range []string{"UserSession", "UserPreference", "RolePermission", "Workflow", "AuditLog"} {
		if slices.Contains(types, silent) {
			t.Errorf("RecordTriggerEntityTypes() lists %s, whose changes nobody announces", silent)
		}
	}
	for _, entityType := range types {
		if _, ok := entityTypes[entityType]; !ok {
			t.Errorf("record trigger type %s is not an accepted entity type", entityType)
		}
	}
}

// runEntityNode runs the entity node that performs op on one record of
// entityType against stub.
func runEntityNode(t *testing.T, op entityOp, stub *stubCRUD, entityType string) nodes.NodeResult {
	t.Helper()
	executors := map[entityOp]nodes.ExecutableNode{
		opRead: FindEntityNode{}, opCreate: CreateEntityNode{}, opUpdate: UpdateEntityNode{}, opDelete: DeleteEntityNode{},
	}
	res, err := executors[op].Execute(nodes.NodeContext{
		Ctx: context.Background(), Env: nodes.Env{CRUD: stub},
		Inputs: map[string]any{"entityType": entityType, "entityId": "x", "data": map[string]any{"notes": "n"}},
	})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	return res
}

func TestFindEntityNodePaging(t *testing.T) {
	stub := &stubCRUD{}
	var gotLimit, gotOffset int
	stub.listFn = func(_ context.Context, _ string, _ map[string]any, limit, offset int) ([]map[string]any, int, error) {
		gotLimit, gotOffset = limit, offset
		return nil, 0, nil
	}
	run := func(inputs map[string]any) nodes.NodeResult {
		inputs["entityType"] = "Product"
		res, err := FindEntityNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{CRUD: stub}, Inputs: inputs})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := run(map[string]any{}); res.Error != "" || gotLimit != 100 || gotOffset != 0 {
		t.Fatalf("defaults: limit %d offset %d error %q", gotLimit, gotOffset, res.Error)
	}
	if items, ok := run(map[string]any{}).Outputs["items"].([]any); !ok || items == nil {
		t.Fatal("an empty result must be an empty list, not null")
	}
	// The page is not capped here: the ERP clamps it to the entity's own maximum.
	if res := run(map[string]any{"limit": "5000", "offset": 20.0}); res.Error != "" || gotLimit != 5000 || gotOffset != 20 {
		t.Fatalf("explicit paging: limit %d offset %d error %q", gotLimit, gotOffset, res.Error)
	}
	for _, bad := range []map[string]any{{"limit": 0.0}, {"limit": -5.0}, {"limit": "many"}, {"limit": 2.5}, {"offset": -1.0}} {
		if res := run(bad); !strings.Contains(res.Error, "must be a whole number") {
			t.Fatalf("paging %v must be rejected, got %q", bad, res.Error)
		}
	}
}

func TestEntityMutationNodesValidateInputs(t *testing.T) {
	stub := &stubCRUD{}
	env := nodes.Env{CRUD: stub}

	res, _ := CreateEntityNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Env:    env,
		Inputs: map[string]any{"entityType": "Forbidden", "data": map[string]any{}},
	})
	if res.Error == "" {
		t.Fatal("expected disallowed entity type error")
	}

	res, _ = UpdateEntityNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Env:    env,
		Inputs: map[string]any{"entityType": "Product", "entityId": "p1", "data": map[string]any{}},
	})
	if res.Error == "" {
		t.Fatal("expected empty update data error")
	}

	res, _ = DeleteEntityNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Env:    env,
		Inputs: map[string]any{"entityType": "Product"},
	})
	if res.Error == "" {
		t.Fatal("expected missing entityId error")
	}
}

func TestUpdateFindAndDeleteEntityNodes(t *testing.T) {
	stub := &stubCRUD{}
	env := nodes.Env{CRUD: stub}

	res, err := UpdateEntityNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: env,
		Inputs: map[string]any{
			"entityType": "Product",
			"entityId":   "p1",
			"data":       map[string]any{"name": "Widget"},
		},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("update result error=%q err=%v", res.Error, err)
	}
	if stub.updated["id"] != "p1" {
		t.Fatalf("updated = %#v", stub.updated)
	}

	res, err = FindEntityNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Env:    env,
		Inputs: map[string]any{"entityType": "Product", "entityId": "p1"},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("find get result error=%q err=%v", res.Error, err)
	}
	if res.Outputs["record"].(map[string]any)["id"] != "p1" {
		t.Fatalf("find get outputs = %#v", res.Outputs)
	}

	stub.listFn = func(_ context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
		if entityType != "Product" || filters["status"] != "active" || limit != 25 || offset != 5 {
			t.Fatalf("list call entity=%q filters=%#v limit=%d offset=%d", entityType, filters, limit, offset)
		}
		return []map[string]any{{"id": "p1"}}, 1, nil
	}
	res, err = FindEntityNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: env,
		Inputs: map[string]any{
			"entityType": "Product",
			"filters":    map[string]any{"status": "active"},
			"limit":      float64(25),
			"offset":     float64(5),
		},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("find list result error=%q err=%v", res.Error, err)
	}
	if res.Outputs["total"] != 1.0 {
		t.Fatalf("total must be a JSON number, got %#v", res.Outputs)
	}
	if problem := nodes.JSONShapeProblem(res.Outputs); problem != "" {
		t.Fatalf("list outputs must be plain JSON for downstream nodes: %s", problem)
	}

	res, err = DeleteEntityNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Env:    env,
		Inputs: map[string]any{"entityType": "Product", "entityId": "p1"},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("delete result error=%q err=%v", res.Error, err)
	}
	if stub.deletedEntity != "Product" || stub.deletedID != "p1" || res.Outputs["deleted"] != true {
		t.Fatalf("delete state entity=%q id=%q outputs=%#v", stub.deletedEntity, stub.deletedID, res.Outputs)
	}
}

// Filters and data usually arrive as JSON text with values filled in from the
// run. Text that is not an object (a name with a quote in it broke the JSON)
// must fail the node: read as "no filters" it lists every record, and as "no
// data" it asks the ERP for an empty one.
func TestEntityNodesRefuseFiltersAndDataThatAreNotObjects(t *testing.T) {
	broken := `{"full_name": "Dan "The Man" Smith"}`
	tests := map[string]struct {
		node   nodes.ExecutableNode
		inputs map[string]any
		want   string
	}{
		"find with broken filters":  {FindEntityNode{}, map[string]any{"entityType": "Customer", "filters": broken}, "filters must be a JSON object"},
		"find with a list":          {FindEntityNode{}, map[string]any{"entityType": "Customer", "filters": []any{"active"}}, "filters must be a JSON object"},
		"create with broken data":   {CreateEntityNode{}, map[string]any{"entityType": "Customer", "data": broken}, "data must be a JSON object"},
		"update with broken data":   {UpdateEntityNode{}, map[string]any{"entityType": "Customer", "entityId": "c1", "data": broken}, "data must be a JSON object"},
		"update with a number data": {UpdateEntityNode{}, map[string]any{"entityType": "Customer", "entityId": "c1", "data": 5.0}, "data must be a JSON object"},
	}
	for name, tc := range tests {
		stub := &stubCRUD{listFn: func(context.Context, string, map[string]any, int, int) ([]map[string]any, int, error) {
			t.Errorf("%s: the ERP was asked for a list", name)
			return nil, 0, nil
		}}
		res, err := tc.node.Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{CRUD: stub}, Inputs: tc.inputs})
		if err != nil || !strings.Contains(res.Error, tc.want) || stub.touched() {
			t.Errorf("%s: error = %q (err %v), wrote %v; want %q and no write", name, res.Error, err, stub.touched(), tc.want)
		}
	}

	// Unset filters still list everything, and JSON text of an object is read.
	for _, filters := range []any{nil, "", " null ", map[string]any{}} {
		listed := false
		stub := &stubCRUD{listFn: func(_ context.Context, _ string, got map[string]any, _, _ int) ([]map[string]any, int, error) {
			listed = len(got) == 0
			return nil, 0, nil
		}}
		res, _ := FindEntityNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{CRUD: stub}, Inputs: map[string]any{"entityType": "Customer", "filters": filters}})
		if res.Error != "" || !listed {
			t.Errorf("filters %#v: error %q, listed without filters %v", filters, res.Error, listed)
		}
	}
	stub := &stubCRUD{listFn: func(_ context.Context, _ string, got map[string]any, _, _ int) ([]map[string]any, int, error) {
		if got["status"] != "active" {
			t.Errorf("filters given as JSON text reached the ERP as %#v", got)
		}
		return nil, 0, nil
	}}
	if res, _ := (FindEntityNode{}).Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{CRUD: stub}, Inputs: map[string]any{"entityType": "Customer", "filters": `{"status": "active"}`}}); res.Error != "" {
		t.Errorf("filters as JSON text: %s", res.Error)
	}
}

func TestSendNotificationNodeCreatesNotification(t *testing.T) {
	stub := &stubCRUD{}
	res, err := SendNotificationNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: nodes.Env{CRUD: stub},
		Inputs: map[string]any{
			"title":            "Heads up",
			"message":          "Workflow finished",
			"userId":           "u1",
			"notificationType": "alert",
		},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("notification result error=%q err=%v", res.Error, err)
	}
	data := stub.created["data"].(map[string]any)
	if stub.created["entityType"] != "Notification" || data["auth_user_id"] != "u1" || data["type"] != "alert" {
		t.Fatalf("notification create = %#v", stub.created)
	}

	res, _ = SendNotificationNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Env:    nodes.Env{CRUD: stub},
		Inputs: map[string]any{"title": "Missing message"},
	})
	if res.Error == "" {
		t.Fatal("expected notification validation error")
	}
}

// A user's notification list holds the rows addressed to that user, so a
// notification without a recipient is one nobody ever sees.
func TestSendNotificationNodeDefaultsToTheUserTheRunActsFor(t *testing.T) {
	inputs := map[string]any{"title": "Low stock", "message": "Reorder the product"}
	signedIn := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "starter", Role: "manager"})
	runs := map[string]struct {
		ctx       context.Context
		recipient string
	}{
		"started by a signed-in user": {signedIn, "starter"},
		"started by the ERP":          {nodes.WithActingUser(context.Background(), "owner"), "owner"},
	}
	for name, run := range runs {
		stub := &stubCRUD{}
		res, err := SendNotificationNode{}.Execute(nodes.NodeContext{Ctx: run.ctx, Env: nodes.Env{CRUD: stub}, Inputs: inputs})
		if err != nil || res.Error != "" {
			t.Fatalf("%s: error=%q err=%v", name, res.Error, err)
		}
		if got := stub.created["data"].(map[string]any)["auth_user_id"]; got != run.recipient {
			t.Errorf("%s: recipient = %v, want %q", name, got, run.recipient)
		}
	}

	// A run pinned to a role (an internal job) has a role and no user.
	automation := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "platform_admin"})
	stub := &stubCRUD{}
	res, _ := SendNotificationNode{}.Execute(nodes.NodeContext{Ctx: automation, Env: nodes.Env{CRUD: stub}, Inputs: inputs})
	if !strings.Contains(res.Error, "userId") || stub.touched() {
		t.Fatalf("a run with no user must fail without creating a notification, got error %q, created %#v", res.Error, stub.created)
	}
}

// A role recipient notifies every active user holding the role, by role
// type or by the base role of a custom role, once each.
func TestSendNotificationNodeNotifiesEveryoneHoldingARole(t *testing.T) {
	var recipients []string
	// m4 is a manager of another company: not told. m3 holds a tenant-wide
	// grant (no company): told.
	assignments := []map[string]any{
		{"member_id": "mem-1", "auth_user_id": "legacy-1", "role_type": "manager", "company_id": "c1"},
		{"auth_user_id": "m1", "role_type": "manager", "company_id": "c1"},
		{"user_id": "u-2", "role_type": "manager", "company_id": "c1"},
		{"auth_user_id": "m2", "role_type": "manager", "company_id": "c1"},
		{"auth_user_id": "m2", "base_role_type": "manager", "company_id": "c1"},
		{"auth_user_id": "m3", "base_role_type": "manager"},
		{"auth_user_id": "m4", "base_role_type": "manager", "company_id": "c2"},
		{"auth_user_id": "s1", "role_id": "shift-lead", "company_id": "c1"},
	}
	stub := &stubCRUD{listFn: func(_ context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
		if entityType != "UserRole" || filters["is_active"] != true {
			t.Fatalf("list %s %v", entityType, filters)
		}
		if _, ok := filters["company_id"]; !ok {
			t.Fatalf("a role list in a company must filter by company in the query, got %v", filters)
		}
		return userRolePage(assignments, filters, limit, offset)
	}}
	counting := &recordingCRUD{stubCRUD: stub, created: &recipients}
	inCompany := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	res, err := SendNotificationNode{}.Execute(nodes.NodeContext{
		Ctx: inCompany, Env: nodes.Env{CRUD: counting},
		Inputs: map[string]any{"title": "PO approved", "message": "PO-1 was approved", "role": " manager "},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("error=%q err=%v", res.Error, err)
	}
	if strings.Join(recipients, ",") != "mem-1,m1,u-2,m2,m3" || res.Outputs["recipients"] != 5.0 {
		t.Fatalf("recipients = %v, output %v", recipients, res.Outputs["recipients"])
	}

	// A custom role is picked by its id.
	recipients = nil
	res, _ = SendNotificationNode{}.Execute(nodes.NodeContext{
		Ctx: inCompany, Env: nodes.Env{CRUD: counting},
		Inputs: map[string]any{"title": "x", "message": "y", "role": "shift-lead"},
	})
	if res.Error != "" || strings.Join(recipients, ",") != "s1" {
		t.Fatalf("custom role recipients = %v, error %q", recipients, res.Error)
	}

	res, _ = SendNotificationNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(), Env: nodes.Env{CRUD: &stubCRUD{}},
		Inputs: map[string]any{"title": "x", "message": "y", "role": "auditor"},
	})
	if !strings.Contains(res.Error, "holds the role auditor") {
		t.Fatalf("a role nobody holds must fail, got %q", res.Error)
	}
}

// userRolePage answers a UserRole list as the database would: rows matching
// every filter (a nil filter matches a missing value), one page of them.
func userRolePage(rows []map[string]any, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
	var match []map[string]any
	for _, row := range rows {
		ok := true
		for k, v := range filters {
			if k == "is_active" {
				continue
			}
			if got, has := row[k]; (v == nil && has) || (v != nil && got != v) {
				ok = false
				break
			}
		}
		if ok {
			match = append(match, row)
		}
	}
	total := len(match)
	if offset >= total {
		return nil, total, nil
	}
	return match[offset:min(offset+limit, total)], total, nil
}

// A role held by more users than one page reads notifies all of them, and
// in-company holders are found however many other companies' assignments
// the tenant has.
func TestSendNotificationNodeReadsEveryPageOfRoleHolders(t *testing.T) {
	var assignments []map[string]any
	for i := range 450 {
		assignments = append(assignments, map[string]any{"auth_user_id": "other-" + strconv.Itoa(i), "role_type": "cashier", "company_id": "c2"})
	}
	for i := range 450 {
		assignments = append(assignments, map[string]any{"auth_user_id": "u" + strconv.Itoa(i), "role_type": "cashier", "company_id": "c1"})
	}
	var recipients []string
	stub := &stubCRUD{listFn: func(_ context.Context, _ string, filters map[string]any, limit, offset int) ([]map[string]any, int, error) {
		return userRolePage(assignments, filters, limit, offset)
	}}
	inCompany := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	res, err := SendNotificationNode{}.Execute(nodes.NodeContext{
		Ctx: inCompany, Env: nodes.Env{CRUD: &recordingCRUD{stubCRUD: stub, created: &recipients}},
		Inputs: map[string]any{"title": "x", "message": "y", "role": "cashier"},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("error=%q err=%v", res.Error, err)
	}
	if len(recipients) != 450 || res.Outputs["recipients"] != 450.0 {
		t.Fatalf("recipients = %d, output %v", len(recipients), res.Outputs["recipients"])
	}
	for _, r := range recipients {
		if strings.HasPrefix(r, "other-") {
			t.Fatalf("another company's cashier %s was notified", r)
		}
	}
}

// recordingCRUD records the recipient of every notification created.
type recordingCRUD struct {
	*stubCRUD
	created *[]string
}

func (r *recordingCRUD) Create(ctx context.Context, entityType string, data map[string]any) (map[string]any, error) {
	*r.created = append(*r.created, nodes.CoerceString(data["auth_user_id"]))
	return r.stubCRUD.Create(ctx, entityType, data)
}

func TestReceiveERPEventNode(t *testing.T) {
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{
		EventType: string(events.StockLow),
		TenantID:  "t1", CompanyID: "c1",
		Payload: map[string]any{"product_id": "p1"},
	}}
	nc := nodes.NodeContext{Ctx: context.Background(), Env: env}
	res, err := ReceiveERPEventNode{}.Execute(nc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs["eventType"] != string(events.StockLow) {
		t.Fatalf("got %v", res.Outputs["eventType"])
	}
	if res.Outputs["entityType"] != "" {
		t.Fatalf("an event that names no entity has no entity type, got %v", res.Outputs["entityType"])
	}

	// order.created does not say which kind of order; the payload does.
	order := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{
		EventType: string(events.OrderCreated), EntityID: "po-1",
		Payload: map[string]any{"entity_type": "PurchaseOrder", "status": "draft"},
	}}
	res, _ = ReceiveERPEventNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: order})
	if res.Outputs["entityType"] != "PurchaseOrder" || res.Outputs["entityId"] != "po-1" {
		t.Fatalf("the trigger must expose the order kind, got %#v", res.Outputs)
	}

	manual, _ := ReceiveERPEventNode{}.Execute(nodes.NodeContext{Ctx: context.Background(), Env: nodes.Env{}})
	for _, port := range receiveERPEventType.Outputs {
		if _, ok := manual.Outputs[port.Name]; !ok {
			t.Fatalf("a manual run must still emit every declared output, %s is missing", port.Name)
		}
	}
}

func TestConditionNodeCELBareField(t *testing.T) {
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{
		Payload: map[string]any{"amount": 1500.0, "status": "approved"},
	}}
	res, err := ConditionNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: env,
		Inputs: map[string]any{
			"cel_expression": "amount > 1000 && entity.status == 'approved'",
			"input":          map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	if res.Outputs["result"] != true {
		t.Fatalf("result = %#v", res.Outputs["result"])
	}
	if _, ok := res.Outputs["true"]; !ok {
		t.Fatal("expected true branch")
	}
	if _, ok := res.Outputs["false"]; ok {
		t.Fatal("false branch should be omitted")
	}

	miss, err := ConditionNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: env,
		Inputs: map[string]any{
			"cel_expression": "amount > 1000",
			"input":          map[string]any{"amount": 10.0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if miss.Outputs["result"] != false {
		t.Fatalf("wired input should win over the event payload, got %#v", miss.Outputs)
	}
	if _, ok := miss.Outputs["false"]; !ok {
		t.Fatal("expected false branch")
	}
	if _, ok := miss.Outputs["true"]; ok {
		t.Fatal("true branch should be omitted")
	}

	blank, err := ConditionNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: env,
		Inputs: map[string]any{
			"cel_expression": "entity.phone == '' && amount * 0.1 > 100",
			"input":          map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if blank.Error != "" || blank.Outputs["result"] != true {
		t.Fatalf("missing phone and scaled amount: %#v", blank)
	}
	broken, err := ConditionNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: env,
		Inputs: map[string]any{
			"cel_expression": "amount >",
			"input":          map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if broken.Error == "" {
		t.Fatal("a broken expression should still fail the condition")
	}
}

func TestConditionNode(t *testing.T) {
	nc := nodes.NodeContext{
		Ctx: context.Background(),
		Inputs: map[string]any{
			"field": "qty", "operator": "lt", "value": "5",
			"input": map[string]any{"qty": "3"},
		},
		Env: nodes.Env{},
	}
	res, err := ConditionNode{}.Execute(nc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs["result"] != true {
		t.Fatalf("expected true, got %v", res.Outputs["result"])
	}
}

func containsAll(s string, values ...string) bool {
	for _, value := range values {
		if !strings.Contains(s, value) {
			return false
		}
	}
	return true
}
