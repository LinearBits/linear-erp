---
sidebar_position: 1
---

# Workflow Module

Documentation for the `workflow` backend module in **linear-erp**.

## Overview

The module runs two things: **business rules**, which decide how the ERP behaves, and **workflows**, which run steps when something happens.

"How your rules work" is for everybody who wants to understand or change a rule. The sections after it say how rules and workflows are built.

## How your rules work

A rule is a question that the ERP asks at a certain moment, and a table that answers it. "May this customer buy on account?" is one. "Who approves this order?" is another. When you change the table and publish it, the ERP goes by the new answers at once, in every app.

A rule tells you:

- **when it is asked**, such as "When a sale on account is completed";
- **what it is told**, which is what the conditions of a row can look at;
- **what it answers**, and what the ERP does because of each answer.

Its page puts these together under **How this rule works**, from the top: when it is asked, what it looks at, what decides, and what happens with each answer. It says whose table decides now, and one button leads to that table. Everybody who may see rules can read it. Only people who may edit rules can change something there.

The rows of a table are read from the top, and the first one that fits answers. Put the special cases first and the row for everything else last. A table does not have to give every answer, only the one that decides. The check before you publish says so when that one is missing.

### When a rule has to go different ways

One table is enough for most rules. When yours has to treat some cases in another way, choose **Make it a tree** on its page. The table becomes a step of a tree. You add steps that send each case one way or another, and every way can have rows of its own. A tree is saved, tried and published like a table.

### Which version decides

The first of these that exists decides:

1. the version your company published;
2. the version your workspace made for all its companies;
3. the standard version that comes with the ERP.

A few standard versions are **only an example**. They show what a table can look like, and nothing of them counts until you publish a version of your own. This is so for booking cancellations, membership tiers, prices, overdue subscriptions, overtime and tips.

The rules for prices, promotions and loyalty points also have a **switch**, “Ask this rule”, on their page. While it is off, the ERP does not ask the rule at all, and publishing a version does not change that. The page says so before you publish and offers to turn it on. While nobody has touched the switch, a version of your own counts as soon as it is published.

### The steps around a table

Six rules do more than ask their table: prices, promotions, loyalty points, the closing of a till, the lowest price and who approves a record. They list their steps in the order they run. These are the steps of a price:

| Step                | What it does                                                                | When you leave it out                                                      |
| ------------------- | --------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| Product price       | Takes the price and the cost price of the product                           | It cannot be left out                                                      |
| Variant price       | Takes the price of the variant instead, when the variant has one of its own | A variant costs what its product costs, unless a price list says otherwise |
| Price list          | Takes the price of the price list that counts for this sale instead         | Price lists do not count                                                   |
| The table           | Your rows say what the item costs. When none fits, the price so far stays   | It cannot be left out                                                      |
| Customer's discount | Takes off what the customer always gets                                     | Everybody pays the price of the table                                      |
| Final price         | Works out what one unit and the whole line cost                             | It cannot be left out                                                      |

- The table of such a rule stands between the other steps, so it can look at what they worked out. The table for prices knows the price so far, the price of the price list and the cost.
- A step that can be left out has a switch on the page of the rule, and says what happens without it. Turn the switch off to leave the step out, and on to put it back.
- In the rule for approvals only the step that waits for the decision can be left out. The approver is asked all the same.
- The ERP can get a new step later. A rule that you published before keeps the steps it had, and says which ones the standard version has and yours does not.
- **Back to the standard steps** puts back every step that was left out and takes out the ones your company added. Your table stays as it is.
- Steps are changed in your draft, like the rows of the table. The rule goes on as before until you publish it.

### Trying a rule

Everybody who may see a rule can try the version that is saved. The six rules that run through steps are the exception: their steps look up prices and costs, so only people who may change rules can try them. A trial decides nothing and is not kept. It says which row fitted, with a button that leads to the row. For a rule with steps, each step under **How this rule works** then says what it changed. For a price, that can be 40 → 50 for the variant and 50 → 30 for the price list.

Before a rule is published, it is checked. The check points out rows that can never be reached, cases that no row covers, columns that nobody reads, often with the name that was probably meant, and an approver whose role may not open that kind of record.

### What a rule decided

- A rule lists what its published version decided: what it was told, the row that fitted, the answer, and the person or the workflow that asked.
- A record lists what rules decided about it, such as why an order went to a manager or why a return was refused. You see it when you may see rules and may open the record.
- A rule that runs for every line of a cart, such as the price of an item, keeps its decisions with the rule and not with the sale.
- A sale that a till made without a connection has already taken place when the rules are asked about it. It is booked, and the people who approve at the till are told what a rule says against it.
- Decisions are kept as long as the runs of workflows (Settings → Workflow).

### Changes that need approval

When your company wants a second person to approve changes, a change waits until somebody else approves it, and the version before it goes on deciding. The versions of a rule say who sent a change, who approved it, and who sent it back and why.

## Business rules

A business rule is a logic key in the catalog (`backend/internal/modules/workflow/logic/catalog`), such as `sales.credit_check` or `pricing.resolve`. ERP services decide each one through `logicinvoke`.

A rule is decided with the first of these that exists:

1. the company's published revision;
2. the tenant or platform template it inherits;
3. the Go default in the calling service.

Records that a rule decided keep `raw_payload.logic_applied` entries: `{key, source, revision, outcome}`.

Catalog entries carry `entity:<Type>` tags, so a record type lists the rules that decide it (`GET logic/catalog?entityType=`). Every catalog key needs at least one default entity link. `TestEveryCatalogRuleHasDefaultEntityLinks` enforces this.

### The words of a rule

Everything the first part of this page speaks of comes with the rule, in `GET logic/catalog` and `GET logic/{logicKey}`. A screen keeps no list of its own.

| Field                                    | What it holds                                                                                                                                                                                                      |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `hook.when`                              | When the rule is asked. For a rule on a record or an action, `hook` also names the place (`entity`, `moment`, `function`).                                                                                         |
| `inputSchema`, `outputSchema`            | What the rule is told and answers. Every field has a `title` (a label) and a `description` (where the value comes from, or what the ERP does because of the answer).                                               |
| `tableInputSchema`, `tableOutputSchema`  | What the table reads and answers. It differs from the two above only for `pricing.resolve`.                                                                                                                        |
| `example`                                | The standard version is only an example.                                                                                                                                                                           |
| `switch`                                 | `{flag, on, set}` of the rules with a switch. `set` is false while nobody has touched it.                                                                                                                          |
| `steps`, `standardSteps`, `missingSteps` | Only with one rule, and only for the six that run through steps: what each step does, whether it is optional and what happens without it; whether they are the standard ones; and which standard ones are missing. |

- The words are in `logic/catalog/*.go` and `logic/lifecycle/step_words.go`. `TestEveryRuleSaysWhenItIsAskedAndWhatItsFieldsMean` fails for a rule, an input or an answer without them.
- `PUT logic/{logicKey}/graph` refuses steps that leave out one the rule needs, and says why. A rule that already runs without it can still be edited.
- `POST logic/{logicKey}/steps/reset` gives the draft the standard steps back and keeps the table. `leaveOut` names optional steps to do without.
- `web/apps/erp/components/automationStanding.ts` works out whose version decides from `source`, `published`, `example` and `switch`. The page of a rule and every list of rules go by it.

### The history of a record

A decision is stored in `logic_executions` with the record it is about, and `GET logic-executions?entityType=&entityId=` lists them. `logic/catalog/records.go` says which input of a built-in rule is the record. A module names it where no input does:

- `runner.ForRecord(ctx, "Invoice", id)` before it asks a rule;
- `approvalchain.ForRecord(ctx, id)` before it looks for who approves a record. `approvalchain.Route` does so by itself.

A preview uses `runner.OnlyAsking(ctx)`, and functions registered with `WithReadOnly` run that way, so what they ask is not in the history of a record. Runs of a draft are not stored at all.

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
- for each switch, the branches taken (`branches`);
- the fields the step changed (`changed`: `field`, `before`, `after`), with long values cut short and secrets left out.

There are two ways to get it:

- `logic.Zen.ExplainPath` is for production evaluations, such as rule runs and decision-table nodes. It keeps the path and what each step changed, not each step's input and output.
- `logic.Zen.Explain` is for an author's document. It also keeps each step's input and output. Its failures are returned to the author and are not logged as platform errors. Author documents run through a small gate, so they can never hold every engine slot that production decisions need. When the gate is full, the request gets `429` with "try again in a moment".

Before evaluating, both add what production adds to the rule's input (`EnrichLogicTableInput`), so a scenario takes the same path as production.

A rule that runs through steps also records them as `trace.graph_steps`: `node_id`, `type`, `title`, `status`, and `changed` as above. A decision of the approval rule keeps them as `trace.steps`, because it waits there for the approver.

Several surfaces show this path:

- the scenario panel. Editors evaluate an unsaved draft through `POST logic/{logicKey}/decision-tables/evaluate`, which needs `workflowlogic.edit`, accepts only catalog rules and documents up to 256 KiB. Readers evaluate the saved tree through `POST decision-tables/{id}/evaluate`;
- the simulator. `POST logic/{logicKey}/simulate` runs the saved rule on what you type: with `workflowlogic.view` a rule that has only its table, with `workflowlogic.edit` also one that runs through steps. `POST logic/{logicKey}/try` tries a rule on a record or an action with a real record: with `workflowlogic.view` the saved rule, with `workflowlogic.edit` also one that is still being written;
- "How this rule works" on the page of a rule (`pages/LogicHowItWorks.tsx`), after a try: what each step changed, and the way to the row that decided;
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
- **In-place logic flow canvas dialog:** clicking any rule, decision tree, record decision chip, refusal link, policy notice, approval source, workflow step (`business_rule` / `decision_table`), or workflow run across the ERP opens a centered `ErpDialog` (`LogicFlowDialog`, lazily mounted via `apps/erp/components/LogicFlowHost.tsx` and `shell/moduleRegistry.ts`) showing the actual interactive React Flow decision tree/pipeline or workflow graph right over the active screen, with execution trace highlighting, clickable step inspection, inline editing, live dry-run tries, history, version diffs, and a breadcrumb drill-down stack (e.g. Workflow → Business rule → Decision tree). Cmd/Ctrl-click preserves opening the full Studio/Designer route.
- **Approvals inbox:** each request names the chain, rule or workflow that asks for it. People who may approve changes of business rules see how many wait (`GET logic/revisions/pending`; `GET workflows/revisions/pending` lists the changes of workflows).
- **Deep links:** `/erp/workflow/logic-studio?rule=<key>[&tab=…]` opens a rule. `?new=<place>` adds a rule before a record or an action (the places come from `GET logic/places`), and `?new=tree` starts a decision tree. `/erp/workflow?new=<RecordType>` starts a workflow for a record type, and `/erp/workflow/executions?record=<RecordType>&id=<id>` lists the runs of one record.

## Module Specification

| Property | Value |
| --- | --- |
| **Module ID** | `workflow` |
| **Suite** | Automation & AI (`automation`) |
| **Logical Schema** | `erp` |
| **Symmetry Tier** | `exception` |
| **Workspace Policy** | Essential (always on; cannot be disabled) |
| **HTTP Mount** | Plugin prefix (`/api/v1/plugins/workflow`) · custom prefix `/workflow` |
| **Frontend Module(s)** | Workflows (`/erp/workflow`) |
| **Source Directory** | `backend/internal/modules/workflow` |

## Entities & Lifecycles

| Entity | Table | Mode | Fields | Statuses (Default) | Filter Fields | Sort Fields |
| --- | --- | --- | --- | --- | --- | --- |
| `workflow` | `workflows` | Read / Write | 28 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `workflowexecution` | `workflow_executions` | Read-only | 20 | `idle`, `submitted`, `executing`, `completed`, `error`, `cancelled`, `paused`, `exhausted`, `skipped`, `pending` (default: `pending`) | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `workflowtemplate` | `workflow_templates` | Read / Write | 12 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `decisiontable` | `decision_tables` | Read-only | 18 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `platformlogictemplate` | `platform_logic_templates` | Read / Write | 18 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `tenantlogictemplate` | `tenant_logic_templates` | Read / Write | 21 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `platformworkflowtemplate` | `platform_workflow_templates` | Read / Write | 16 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |
| `tenantworkflowtemplate` | `tenant_workflow_templates` | Read / Write | 19 | — | `id`, `tenant_id`, `company_id`, `status`, `created_at`, `updated_at`, `deleted_at`, `archived`, `name`, `number` | `id`, `name`, `created_at`, `updated_at` |

## Business Functions

Invoked via `POST /api/v1/functions/<name>`:

| Function | Access | Accepted Input Fields |
| --- | --- | --- |
| `executeWorkflow` | Mutating | — |
| `getWorkflowSettingsInfo` | Read-only | — |
| `setWorkflowRuleSwitches` | Mutating | `loyalty_rules`, `pricing_rules`, `promotion_rules` |

## HTTP Endpoints

| Method | Path | Access |
| --- | --- | --- |
| `GET` | `/api/v1/public/workflow/share/{token}` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/public/workflow/tenants/{tenantId}/ws/{workflowId}` | Public (`unauthenticated / token`) |
| `POST` | `/api/v1/public/workflow/trigger/{tenantId}/workflows/{id}` | Public (`unauthenticated / token`) |
| `GET` | `/api/v1/workflow/platform/feature-flags/revisions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/feature-flags/revisions/{revisionId}/approve` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/feature-flags/revisions/{revisionId}/reject` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/feature-flags/revisions/{revisionId}/request-live-restore` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/feature-flags/submit` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/logic/catalog` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/logic/templates` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/logic/templates` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/platform/logic/templates/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/logic/templates/{id}` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/platform/logic/templates/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/logic/templates/{id}/revisions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/revisions/{revisionId}/approve` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/revisions/{revisionId}/reject` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/revisions/{revisionId}/request-live-restore` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/logic/templates/{id}/submit` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/logic/validate/{logicKey}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/logic/{logicKey}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/workflow/templates` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/workflow/templates` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/platform/workflow/templates/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/workflow/templates/{id}` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/platform/workflow/templates/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions/{revisionId}/approve` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions/{revisionId}/reject` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/revisions/{revisionId}/request-live-restore` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/platform/workflow/templates/{id}/submit` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/templates/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/canvas/documents` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates/{id}` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates/{id}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/canvas/templates/{id}/instantiate` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/catalog` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/decision-tables` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/decision-tables/{id}/evaluate` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/dependencies` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/events/stream` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/executions` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/executions/{id}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/executions/{id}/cancel` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/executions/{id}/retry` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/expression/functions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/expression/preview` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions/{revisionId}/approve` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions/{revisionId}/reject` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/revisions/{revisionId}/request-live-restore` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/feature-flags/submit` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/layout/evaluate` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-executions` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-executions/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/runs` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/{runId}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/{runId}/cancel` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic-processes/{runId}/signal` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/approval-gate` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/logic/approval-gate` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/catalog` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/places` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/revisions/pending` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/templates` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}` | Authenticated (`workspace / platform`) |
| `PATCH` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}/fork-tenant` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/templates/{templateId}/install` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/tenant-templates` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/decision-tables` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/decision-tables` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/decision-tables/evaluate` | Authenticated (`workspace / platform`) |
| `PATCH` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/entity-links` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/execute` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/executions` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/export` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/graph` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/guide` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/import` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/platform-default` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/process/runs` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/process/start` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/publish` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/reset` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/approve` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/reject` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/request-live-restore` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/restore-draft` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/revisions/{revisionId}/withdraw` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/simulate` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/steps/reset` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/submit` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/templates` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/try` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/unpublish` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/logic/{logicKey}/validate` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/record-fields/{entityType}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/secrets/` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/secrets/` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/secrets/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/secrets/{id}` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/secrets/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflow/templates` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflow/templates/{templateId}/fork-tenant` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflow/tenant-templates` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/execute-node` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/from-template` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/revisions/pending` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/schedule/preview` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/dependencies` | Authenticated (`workspace / platform`) |
| `PATCH` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/enabled` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/endpoint-trigger` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/execute` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/execute/dev` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/publish` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/approve` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/reject` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/request-live-restore` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/restore-draft` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/revisions/{revisionId}/withdraw` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/run-node` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/schedule` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/collaborators` | Authenticated (`workspace / platform`) |
| `DELETE` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/collaborators/{userId}` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/collaborators/{userId}` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/link` | Authenticated (`workspace / platform`) |
| `PUT` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/sharing/visibility` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/submit` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/trigger-test` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/tenants/{tenantId}/workflows/{id}/webhook-secret` | Authenticated (`workspace / platform`) |
| `GET` | `/api/v1/workflow/types` | Authenticated (`workspace / platform`) |
| `POST` | `/api/v1/workflow/ws-ticket` | Authenticated (`workspace / platform`) |

## Permissions & Business Rules

- **Declared Permissions**: `workflow` (view, create, edit, delete, manage, configure); `logicbundle` (view, create, edit, delete, publish)
- **Workflow Business Rules**: Supports standard `record.<entity>.<moment>` and `action.<function>` rule hooks.

## Capabilities, Events & Tables

- **Provides**: `CapWorkflow`, `CapWorkflowOwner`
- **Requires**: `CapAI`, `CapAuthorization`, `CapUserLookup`
- **Uses (Optional)**: `CapCatalogLookup`, `CapCustomerLookup`, `CapFinanceLookup`, `CapInventoryLookup`, `CapSalesLookup`, `CapSalesLoyalty`, `CapSalesPricing`, `CapSalesPromotions`, `CapTaxCalculation`
- **Record Extensions (`Extends`)**: None
- **Publishes Events**: `workflow.run.completed`, `workflow.run.failed`
- **Subscribes Events**: None
- **Owned Tables (`erp.*`)**: `decision_tables`, `erp.workflow_collaborators`, `erp.workflow_feedback`, `logic_bundle_templates`, `logic_executions`, `logic_marketplace_templates`, `logic_process_runs`, `platform_logic_templates`, `platform_workflow_templates`, `tenant_logic_templates`, `tenant_workflow_templates`, `workflow_bot_triggers`, `workflow_bots`, `workflow_collaborators`, `workflow_credential_types`, `workflow_credentials`, `workflow_databases`, `workflow_dataset_items`, `workflow_datasets`, `workflow_email_triggers`, `workflow_emails`, `workflow_endpoint_triggers`, `workflow_endpoints`, `workflow_execution_data`, `workflow_executions`, `workflow_feedback`, `workflow_feedback_criteria`, `workflow_integrations`, `workflow_queues`, `workflow_run_waits`, `workflow_scheduled_triggers`, `workflow_schemas`, `workflow_secrets`, `workflow_shares`, `workflow_tags`, `workflow_templates`, `workflows`, `workflows_tags_mapping`
- **Personal Data (`PersonalData`) Tables**: `erp.workflow_collaborators`, `erp.workflow_feedback`
