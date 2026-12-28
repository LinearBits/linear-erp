// Package nodes defines the executable-node framework for the workflow runtime:
// the ExecutableNode interface every node implements, the NodeType metadata that
// describes a node's ports for the canvas, and the Registry that maps a node
// type id to a factory. Category packages (text, math, logic, ...) live in
// subpackages and self-register from their init() via Register or MustRegister
// against the package-level Default registry.
//
// The package also holds what every category shares: the value conversions of
// values.go, the limits of limits.go and the metadata rules of lint.go. The
// JSON path engine and the "${...}" template engine live in the jsonpath and
// template subpackages.
package nodes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/safehttp"
)

// Parameter describes a node input or output port. It is a structural copy of
// the workflow model Parameter (identical JSON shape). It lives here, with no
// dependency on the parent workflow package, so this package stays a leaf that
// category node packages can import without creating an import cycle.
type Parameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Value       any    `json:"value,omitempty"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Hidden      bool   `json:"hidden,omitempty"`
	// Repeated is carried for saved graphs only. The executor accepts one
	// active edge per input, so no built-in node sets it: a node that takes
	// several values takes them as one array.
	Repeated bool `json:"repeated,omitempty"`
}

// NodeContext is passed to a node's Execute. Inputs holds the resolved input
// values (keyed by input parameter name) gathered from upstream edges and
// statically-configured parameter values. Env is an opaque handle to runtime
// services (secrets, HTTP client, email, ...) supplied by the executor; node
// packages type-assert it to the concrete environment they need (typically the
// Env struct below). Ctx carries cancellation and request scope.
type NodeContext struct {
	Inputs map[string]any
	Env    any
	Ctx    context.Context

	// Outputs carries the node instance's declared output ports (from the saved
	// graph). Most nodes have fixed output names and ignore this.
	Outputs []Parameter

	// Metadata carries the node instance's metadata map (node.metadata in the
	// graph).
	Metadata map[string]string
}

// EmailService is what the send-email node needs from the platform's email
// service (*email.Service satisfies it). Available reports whether a delivery
// backend is configured; SendMessage returns the provider's message id and
// fails, rather than skipping, when the message cannot be delivered.
type EmailService interface {
	Available() bool
	SendMessage(ctx context.Context, message email.Message) (messageID string, err error)
}

// EntityCRUD is the entity contract ERP workflow nodes need. The workflow
// module implements it over the same entity policy as the entity API, for the
// user the run acts for.
type EntityCRUD interface {
	Create(ctx context.Context, entityType string, data map[string]any) (map[string]any, error)
	Update(ctx context.Context, entityType, entityID string, data map[string]any) (map[string]any, error)
	Get(ctx context.Context, entityType, entityID string) (map[string]any, error)
	List(ctx context.Context, entityType string, filters map[string]any, limit, offset int) ([]map[string]any, int, error)
	Delete(ctx context.Context, entityType, entityID string) error
}

// ERPFunctions runs a named ERP function (approveExpense, getTopProducts, ...)
// for the user the run acts for, under the function's own permission, and
// returns its result in plain JSON shape. ERP nodes call it only with function
// names from their own catalogs or verified live lifecycle registrations.
type ERPFunctions interface {
	Call(ctx context.Context, function string, payload map[string]any) (any, error)
}

// DynamicLifecycleSpec describes a lifecycle function resolved directly from
// the live functions registry so newly registered module actions execute
// without regenerating erp_catalog.gen.go.
type DynamicLifecycleSpec struct {
	Function       string
	EntityType     string
	Verb           string
	IDKey          string
	ReasonKey      string
	ReasonRequired bool
	ActionKey      string
}

// LifecycleResolver is optionally implemented by ERPFunctions so
// erp-record-action can resolve lifecycle functions registered dynamically at
// boot beyond the static erp_catalog.gen.go snapshot.
type LifecycleResolver interface {
	ResolveLifecycle(entityType, action string) (DynamicLifecycleSpec, bool)
}

// ERPTriggerData is set on Env.ERPTrigger when a workflow is executed in
// response to a domain event bus message.
type ERPTriggerData struct {
	EventType string
	TenantID  string
	CompanyID string
	ActorID   string
	EntityID  string
	// EntityType is the record type the workflow's trigger is limited to
	// (its entityType input), empty for a trigger on any record. A generic
	// record event (entity.status_changed) is about the record type it names.
	EntityType string `json:",omitempty"`
	Payload    map[string]any
	Timestamp  string
	// ActorEmail, ActorName and TenantName are resolved when the run is
	// queued, for the {{user.email}}, {{user.name}} and {{tenant.name}}
	// template variables.
	ActorEmail string
	ActorName  string
	TenantName string
}

// Env is the concrete runtime environment the executor threads into every node
// via NodeContext.Env. Fields are nil/empty when the corresponding service is
// not wired; nodes must guard for that and surface a clear error rather than panic.
type Env struct {
	HTTP           *http.Client                   // nil → DefaultHTTPClient is used as fallback
	Secrets        map[string]string              // the company's own workflow secrets plus the fields of the credential attached to the step
	Email          EmailService                   // nil → send-email nodes return a clear error
	HTTPTrigger    any                            // *http.HTTPTriggerData when workflow is HTTP-triggered; nil for manual dev runs
	ERPTrigger     *ERPTriggerData                // domain event payload when workflow is event-triggered; nil otherwise
	CronTrigger    *CronTriggerData               // the cron tick when the scheduler started the run; nil otherwise
	Record         map[string]any                 // the record somebody started the run for, as it was then; nil otherwise, and when they may not read it
	Parameters     map[string]any                 // free-form run parameters from a manual/dev execution; seeds entry nodes (e.g. logic-input) when no upstream payload is wired
	TestRun        bool                           // when true, execution is tagged mode=test and may run while workflow is disabled
	Timezone       string                         // the company's IANA timezone; "" → date nodes default to UTC
	TenantID       string                         // the workspace the run belongs to, for {{tenant.id}} when the trigger names none
	TenantName     string                         // its display name, for {{tenant.name}}
	Currency       string                         // the company's base currency (ISO 4217); "" → money is written with 2 decimals
	CRUD           EntityCRUD                     // nil → ERP entity nodes return a clear error
	Functions      ERPFunctions                   // nil → ERP action and report nodes return a clear error
	JS             any                            // scripting.CodeExecutor for logic:core.code_js nodes
	DecisionTables DecisionTableLoader            // nil → decision-table nodes error cleanly
	Logic          LogicValidator                 // nil → logic-input/output skip schema validation
	Rules          BusinessRuleRunner             // nil → business-rule nodes error cleanly (never set inside rules)
	EdgeFunctions  EdgeFunctionRunner             // nil → edge-function nodes error cleanly
	Pricing        plugincaps.SalesPricingPort    // nil → pricing-* nodes error cleanly
	Promotions     plugincaps.SalesPromotionsPort // nil → promotions-* nodes error cleanly
	Loyalty        plugincaps.SalesLoyaltyPort    // nil → loyalty-* nodes error cleanly
	Tax            plugincaps.TaxCalculationPort  // nil → tax-* nodes error cleanly
	AI             plugincaps.AITextPort          // nil → ai-* nodes error cleanly
	// PlatformSecrets are the server's own credentials (the Slack bot token),
	// set only for the tenants allowed to use them. They are kept out of
	// Secrets so that no node can hand one to a workflow: read them through
	// IntegrationSecret, and only to authenticate with the provider itself.
	PlatformSecrets map[string]string
}

// IntegrationSecret returns the credential a built-in integration (the Slack
// send node) authenticates with: the company's own secret of that name or
// the field of the step's credential when there is one, the platform's
// otherwise. The value may only travel to the integration's own provider; a
// node that passes a secret on to the workflow reads Secrets.
func (e Env) IntegrationSecret(name string) string {
	if value := e.Secrets[name]; value != "" {
		return value
	}
	return e.PlatformSecrets[name]
}

// TaxService evaluates document-level taxes for logic graph tax nodes.
type TaxService = plugincaps.TaxCalculationPort

// LoyaltyService resolves customer loyalty context for logic graph loyalty nodes.
type LoyaltyService = plugincaps.SalesLoyaltyPort

// PromotionService matches cart promotions for logic graph promotion nodes.
type PromotionService = plugincaps.SalesPromotionsPort

// PricingService resolves catalog prices for logic graph pricing nodes.
type PricingService = plugincaps.SalesPricingPort

// LogicValidator validates logic graph payloads against catalog schemas.
type LogicValidator interface {
	ValidateLogicInput(logicKey string, input map[string]any) error
	ValidateLogicOutput(logicKey string, output map[string]any) error
}

// DecisionTableLoader loads JDM document bytes for decision-table nodes.
type DecisionTableLoader interface {
	DecisionTableJDM(ctx context.Context, tableID string) ([]byte, error)
}

// DraftDecisionTableLoader is optionally implemented by a DecisionTableLoader
// so workflow test runs (Env.TestRun == true) can preview unpublished draft
// decision tables while live runs remain strictly published-only.
type DraftDecisionTableLoader interface {
	DecisionTableJDMForTest(ctx context.Context, tableID string) (jdm []byte, source string, err error)
}

// BusinessRuleRunner decides a business rule (a logic key) the way the ERP
// does: the company's published revision, else the template it inherits.
type BusinessRuleRunner interface {
	RunBusinessRule(ctx context.Context, ruleKey string, input map[string]any) (BusinessRuleDecision, error)
}

// TestBusinessRuleRunner is optionally implemented by a BusinessRuleRunner so
// workflow test runs (Env.TestRun == true) can preview unpublished custom
// tables while live runs remain strictly published-only.
type TestBusinessRuleRunner interface {
	RunBusinessRuleForTest(ctx context.Context, ruleKey string, input map[string]any) (BusinessRuleDecision, error)
}

// BusinessRuleDecision is one decision of a business rule. Error is a rule
// that ran and failed; the runner's error is a rule that could not run.
type BusinessRuleDecision struct {
	Output     map[string]any
	Source     string // company, tenant or platform
	Revision   int    // the company revision, 0 for an inherited template
	RevisionID string // immutable revision ID when decided by a company revision
	Path       any    // the steps the decision went through, when the rule records them
	Error      string
}

// EdgeFunctionRunner invokes a tenant-scoped published serverless edge
// function by name. Live workflow runs call only published (active) functions.
type EdgeFunctionRunner interface {
	InvokeEdgeFunction(ctx context.Context, name string, payload map[string]any) (EdgeFunctionResult, error)
}

// TestEdgeFunctionRunner is optionally implemented by an EdgeFunctionRunner so
// workflow test runs (Env.TestRun == true) can preview unpublished draft edge
// functions while live runs remain strictly published-only.
type TestEdgeFunctionRunner interface {
	InvokeEdgeFunctionForTest(ctx context.Context, name string, payload map[string]any) (EdgeFunctionResult, error)
}

// EdgeFunctionResult is the outcome of invoking a serverless edge function.
type EdgeFunctionResult struct {
	Result       any
	FunctionID   string
	FunctionName string
	ScriptSHA256 string
	Source       string // published or draft
	Error        string
}

// DefaultHTTPClient is the fallback HTTP client when Env.HTTP is nil.
// It uses the SSRF-hardened safehttp client so workflow nodes that hit
// user- or config-supplied URLs cannot reach private/internal addresses.
// Exported so callers can override globally in tests.
var DefaultHTTPClient = safehttp.NewClient(30 * time.Second)

// HTTPClientFrom returns the node env client, or DefaultHTTPClient when it is missing.
func HTTPClientFrom(nc NodeContext) *http.Client {
	if env, ok := nc.Env.(Env); ok && env.HTTP != nil {
		return env.HTTP
	}
	return DefaultHTTPClient
}

// NodeResult is the outcome of executing a node. Outputs are keyed by output
// parameter name. Error, when non-empty, marks the node as failed. Cost is an
// optional per-node usage/credit count accumulated into the execution total.
type NodeResult struct {
	Outputs map[string]any
	Error   string
	Cost    int
	// NotDelivered is set by a node whose type has SideEffects when it failed
	// before anything left the process (an invalid input, a refused or
	// rate-limited destination). Only such a failure of a side-effecting node
	// is retried by the step's retry setting: any other may have reached the
	// destination, and a retry would send it twice.
	NotDelivered bool
}

// Usage returns the node's recorded usage/credit cost.
func (r NodeResult) Usage() int { return r.Cost }

// ExecutableNode is implemented by every workflow node.
type ExecutableNode interface {
	Execute(nc NodeContext) (NodeResult, error)
}

// NodeType is the static descriptor of a node kind, surfaced to the canvas via
// GET /types. ID is the identifier stored on Node.Type in a saved graph and the
// registry key; Type repeats it for clients that read "type". Category is the
// palette family the node belongs to (one of the Category* constants); Tags
// are search keywords only.
type NodeType struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Type         string         `json:"type"`
	Category     string         `json:"category,omitempty"`
	Description  string         `json:"description,omitempty"`
	Icon         string         `json:"icon,omitempty"`
	Tags         []string       `json:"tags,omitempty"`
	Inputs       []Parameter    `json:"inputs"`
	Outputs      []Parameter    `json:"outputs"`
	ConfigSchema map[string]any `json:"configSchema,omitempty"`
	Credentials  []string       `json:"credentials,omitempty"`
	// SideEffects marks a node that changes something outside the run that a
	// second attempt would change again: it sends a message or an email, or
	// writes to another system. The step's retry setting retries such a node
	// only when its failure says nothing was delivered (NodeResult.NotDelivered),
	// and never re-runs a once-per-item step whose other items went through.
	SideEffects bool `json:"sideEffects,omitempty"`
}

// NodeFactory constructs a fresh ExecutableNode instance for a single execution.
type NodeFactory func() ExecutableNode

// Registry maps node type ids to their metadata and factory.
type Registry struct {
	mu        sync.RWMutex
	types     map[string]NodeType
	factories map[string]NodeFactory
	aliases   map[string]string
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		types:     make(map[string]NodeType),
		factories: make(map[string]NodeFactory),
		aliases:   make(map[string]string),
	}
}

// Register adds a node type and its factory under NodeType.ID (or Type, when
// only that is set; the stored descriptor always carries both). It refuses a
// descriptor without an id, one whose ID and Type disagree, a nil factory, and
// an id that is already taken, so one package can never silently replace
// another package's node.
func (r *Registry) Register(nodeType NodeType, factory NodeFactory) error {
	if nodeType.ID == "" {
		nodeType.ID = nodeType.Type
	}
	if nodeType.Type == "" {
		nodeType.Type = nodeType.ID
	}
	id := nodeType.ID
	if id == "" {
		return errors.New("register node type: the id is empty")
	}
	if nodeType.Type != id {
		return fmt.Errorf("register node type %q: its type is %q, but a node has one identifier", id, nodeType.Type)
	}
	if factory == nil {
		return fmt.Errorf("register node type %q: the factory is nil", id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taken(id) {
		return fmt.Errorf("register node type %q: the id is already registered", id)
	}
	r.types[id] = nodeType
	r.factories[id] = factory
	return nil
}

// MustRegister panics if this registry rejects a required node.
func (r *Registry) MustRegister(nodeType NodeType, factory NodeFactory) {
	if err := r.Register(nodeType, factory); err != nil {
		panic(err)
	}
}

// Alias makes a second id resolve to an already registered node in Create and
// Lookup. An alias keeps graphs saved under an older id working without
// listing the node twice: Types never includes it.
func (r *Registry) Alias(alias, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if alias == "" {
		return fmt.Errorf("alias for node type %q: the alias is empty", id)
	}
	if _, ok := r.types[id]; !ok {
		return fmt.Errorf("alias %q: node type %q is not registered", alias, id)
	}
	if r.taken(alias) {
		return fmt.Errorf("alias %q: the id is already registered", alias)
	}
	r.aliases[alias] = id
	return nil
}

// taken reports whether id already names a node or an alias. The caller holds
// the lock.
func (r *Registry) taken(id string) bool {
	if _, ok := r.types[id]; ok {
		return true
	}
	_, ok := r.aliases[id]
	return ok
}

// resolve follows an alias to the id it stands for. The caller holds the lock.
func (r *Registry) resolve(typeID string) string {
	if id, ok := r.aliases[typeID]; ok {
		return id
	}
	return typeID
}

// Create instantiates a node by its type id. The bool is false if unknown.
func (r *Registry) Create(typeID string) (ExecutableNode, bool) {
	r.mu.RLock()
	factory, ok := r.factories[r.resolve(typeID)]
	r.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return factory(), true
}

// Lookup returns the NodeType metadata for a type id or an alias of one.
func (r *Registry) Lookup(typeID string) (NodeType, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	nt, ok := r.types[r.resolve(typeID)]
	return nt, ok
}

// Types returns all registered node types, sorted by id for stable output.
func (r *Registry) Types() []NodeType {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]NodeType, 0, len(r.types))
	for _, nt := range r.types {
		out = append(out, nt)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Default is the package-level registry that category packages register into
// from their init() functions and that the executor consults by default.
var Default = NewRegistry()

// MustRegister adds a node type and its factory to the Default registry and
// panics when the registry refuses it: a node package that registers an empty
// or duplicate id is a programming error that must stop the build's first
// test, not surface as a missing node at run time. Node packages call it from
// init():
//
//	func init() {
//	    nodes.MustRegister(myNodeType, func() nodes.ExecutableNode { return &MyNode{} })
//	}
func MustRegister(nodeType NodeType, factory NodeFactory) {
	Default.MustRegister(nodeType, factory)
}

// Register is a unified helper to register an ExecutableNode type, automatically
// constructing the factory and allocating memory for pointer or value receiver implementations.
func Register[T ExecutableNode](nodeType NodeType) {
	t := reflect.TypeOf((*T)(nil)).Elem()
	if t.Kind() == reflect.Pointer {
		elemType := t.Elem()
		MustRegister(nodeType, func() ExecutableNode {
			return reflect.New(elemType).Interface().(ExecutableNode)
		})
	} else {
		MustRegister(nodeType, func() ExecutableNode {
			var node T
			return node
		})
	}
}

// MaxHTTPResponseBytes bounds how much of an outbound HTTP response a node
// reads, so a hostile or runaway endpoint cannot exhaust memory.
const MaxHTTPResponseBytes = 10 << 20
