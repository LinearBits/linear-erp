---
sidebar_position: 1
---

# Workflow Module

Documentation for the `workflow` backend module in **linear-erp**.

## Overview

The module runs two things: **business rules**, which decide how the ERP behaves, and **workflows**, which run steps when something happens.

## Business rules

A business rule is a logic key in the catalog (`backend/internal/modules/workflow/logic/catalog`), such as `sales.credit_check` or `pricing.resolve`. ERP services decide each one through `logicinvoke`.

A rule is decided with the first of these that exists:

1. the company's published revision;
2. the tenant or platform template it inherits;
3. the Go default in the calling service.

Records that a rule decided keep `raw_payload.logic_applied` entries: `{key, source, revision, outcome}`.

Catalog entries carry `entity:<Type>` tags, so a record type lists the rules that decide it (`GET logic/catalog?entityType=`). Every catalog key needs at least one default entity link. `TestEveryCatalogRuleHasDefaultEntityLinks` enforces this.

### Decision tables and decision trees

Rules are JDM documents evaluated by the vendored gorules zen engine. A document may hold only these node types:

- `inputNode`
- `outputNode`
- `decisionTableNode`
- `expressionNode`
- `switchNode`

Function and custom nodes are refused.

A single table is edited as a grid. Anything larger is a **decision tree**: a graph of switch, table and expression steps edited on the Logic Studio canvas (`web/modules/automation/workflow/decision-graph`).

Engine behaviour to keep in mind:

- A step passes on only its own outputs unless `passThrough` is on.
- A blank switch condition always matches, and `isDefault` is ignored. So under the first-match hit policy the "Otherwise" branch must come last.

The engine can evaluate with a trace. The trace records:

- each step that ran, in order;
- for each table, the rows that matched (`matchedRules`);
- for each switch, the branches taken (`branches`).

There are two ways to get it:

- `logic.Zen.ExplainPath` is for production evaluations, such as rule runs and decision-table nodes. It keeps only the path, not each step's input and output.
- `logic.Zen.Explain` is for an author's document. It also keeps each step's input and output. Its failures are returned to the author and are not logged as platform errors. Author documents run through a small gate, so they can never hold every engine slot that production decisions need. When the gate is full, the request gets `429` with "try again in a moment".

Before evaluating, both add what production adds to the rule's input (`EnrichLogicTableInput`), so a scenario takes the same path as production.

Several surfaces show this path:

- the scenario panel. Editors evaluate an unsaved draft through `POST logic/{logicKey}/decision-tables/evaluate`, which needs `workflowlogic.edit`, accepts only catalog rules and documents up to 256 KiB. Readers evaluate the saved tree through `POST decision-tables/{id}/evaluate`;
- the simulator;
- run step details. Published rules, both tables and trees, record it as `trace.decision_path`.

## Workflows

A workflow is a graph of executor nodes (`nodes/`, registered in `nodes/nodereg`). The designer edits most nodes as actions (`web/modules/automation/workflow/lib/actions.ts`). Each action names the backend node it is saved as. The node contract snapshot is `nodes/nodereg/testdata/backend-node-registry.json`. Regenerate it with:

```bash
UPDATE_REGISTRY_FIXTURE=1 go test ./internal/modules/workflow/nodes/nodereg/ -run TestRegistryContractFixture
```

### Run business rule

The `business-rule` node decides a rule the way production does:

- It uses the published revision or the inherited template, and never a draft.
- It refuses a rule the company switched off (`features.LogicKeyEnabled`).
- It refuses a process rule (such as `approval.route`). A process runs through its own steps and waits, so one step cannot decide it. The designer's rule picker does not offer process rules.

Inputs:

- `ruleKey`
- `input`: the facts to decide on. When this is empty, the node uses the record that started the run.

Outputs:

- `output`: the decision;
- `source` and `revision`: where the decision came from;
- `trace`: the decision path.

Later steps branch on the decision with a condition whose expression reads it through a template, such as `{{ node["check"].outputs.output.approved == true }}`. The picker suggests a condition that fits the type of the output. The template is resolved before the condition runs; the condition's own CEL sees only the record.

Logic graphs never get the rules port (`logicGraphEnv`), so a rule cannot decide another rule.

## Dynamic Automation Catalog, Publish Lifecycle & Live Sync

The module exposes one live, tenant-scoped, module-aware catalog and full dependency safety across rules, decision trees, workflows, Edge Functions, and ERP modules:

- **Automation Catalog (`GET /api/v1/workflow/tenants/{tenantId}/catalog`):** aggregates live `nodes.Registry` entries, ERP entities and module enablement flags, `erp-record-action` lifecycle verbs merged with the live `functions.Registry.ListLifecycles()`, `erp.KnownEvents`, `logic/catalog` (including `custom.<slug>`), company decision tables, and `serverless_functions`.
- **Call Edge Function (`edge-function` node):** invokes published (`active = true`) Edge Functions via the sandboxed JS executor and records `{functionId, functionName, scriptSha256, source}` in its `trace` output. Workflow test runs (`Env.TestRun`) may preview drafts and mark `source: "draft"`. Pure JDM logic graphs never receive `Env.EdgeFunctions` or `Env.Rules`.
- **Draft → Validate → Publish for Workflows (`POST /api/v1/workflow/tenants/{tenantId}/workflows/{id}/publish`):** validates both the graph structure and live dependencies (enabled modules, published custom rules, non-process rules, published decision tables, published Edge Functions, valid entities and lifecycle verbs). Published workflows execute their immutable `coderevision` snapshot while drafts are edited safely in isolation; test runs always run the draft. Legacy enabled workflows with no published revision yet keep running their stored graph until first publish.
- **Cross-replica & Cross-tab Live Sync (`internal/platform/changenotify`):** rule publishes (`rulecache.Forget`), workflow publishes/toggles/deletes, Edge Function writes, and module toggles broadcast over PostgreSQL `LISTEN/NOTIFY` (`linear_automation_changes`) and stream to open Studio tabs over `GET /api/v1/workflow/tenants/{tenantId}/events/stream` (plus same-browser `BroadcastChannel`).
- **Dependency Impact ("Where used") (`GET /api/v1/workflow/tenants/{tenantId}/dependencies?kind=rule|decision_table|edge_function|entity|module&id=<key>`):** returns referencing workflows (distinguishing `inPublished` vs `inDraft`) and module/entity hooks. Surfaced in Logic Studio, Edge Functions (with unpublish/delete warnings), and Settings → Apps (with module deactivation warnings).

## Browsing

Rules and workflows can be reached from several places:

- **⌘K palette:** every workflow is listed, and so is every rule for users with `workflowlogic:view`. "New decision tree" opens the editor (`apps/erp/shell/PlatformPaletteSync.tsx`).
- **Record pages, lists and boards:** the Automations button (`apps/erp/components/RecordAutomationBar.tsx`) opens what acts on the record type: the rules at each moment, the workflows and the approval chains, each on or off, with the way to add one. For one record it also shows what rules decided about it and which workflows ran. Nothing is read before it is opened, and people who may see neither rules nor workflows do not get the button.
- **Settings of an app:** "Rules and workflows" (`apps/erp/components/ModuleAutomationPanel.tsx`) shows the same for the whole app.
- **A refusal:** when a rule refuses something, the message has a link to that rule for people who may see rules (`apps/erp/components/RuleRefusals.tsx`). The server names the rule in `error.details` as `rule` and `rule_title`.
- **Approvals inbox:** each request names the chain, rule or workflow that asks for it. People who may approve changes of business rules see how many wait.
- **Deep links:** `/erp/workflow/logic-studio?rule=<key>[&tab=…]` opens a rule. `?new=<place>` adds a rule before a record or an action (the places come from `GET logic/places`), and `?new=tree` starts a decision tree. `/erp/workflow?new=<RecordType>` starts a workflow for a record type, and `/erp/workflow/executions?record=<RecordType>&id=<id>` lists the runs of one record.
