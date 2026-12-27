import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { sameRecordType } from '@erp/components/automationIndex';
import {
  AUTOMATION_CATALOG_KEY,
  broadcastAutomationChange,
  dependenciesKey,
  fetchDependencies,
  useAutomationChangeSync,
  type AutomationChangeEvent,
  type AutomationChangeKind,
  type DependencyImpact,
  type DependencyKind,
  type DependentWorkflow,
} from '@erp/hooks/automationSync';
import { type CompanyDecisionTableSummary } from './logicStudio';
import { isFieldKind, type FieldChoice, type FieldKind } from './recordFields';
import { taggedEntities } from './recordTags';
import { schemaRuleFields, type RuleFieldKind } from './ruleFields';
import { objects, record, text } from './value';
import {
  parseWorkflowDocument,
  tenantPath,
  WORKFLOWS_KEY,
  type WorkflowDocument,
} from './workflowApi';

export {
  AUTOMATION_CATALOG_KEY,
  broadcastAutomationChange,
  dependenciesKey,
  fetchDependencies,
  useAutomationChangeSync,
  type AutomationChangeEvent,
  type AutomationChangeKind,
  type DependencyImpact,
  type DependencyKind,
  type DependentWorkflow,
};

export interface CatalogEntity {
  readonly type: string;
  readonly module: string;
  readonly moduleEnabled: boolean;
  readonly readable: boolean;
  readonly creatable: boolean;
  readonly updatable: boolean;
  readonly deletable: boolean;
  /** Its app keeps it to itself: a workflow can start on it, and do nothing else with it. */
  readonly announced?: boolean | undefined;
}

/** Whether an app keeps the records of a type to itself, so that nobody can list, choose or open one. */
export const isKeptType = (
  entities: readonly CatalogEntity[] | undefined,
  entityType: string,
): boolean =>
  entities?.some(({ type, announced }) => announced === true && sameRecordType(type, entityType)) ??
  false;

export interface CatalogLifecycleAction {
  readonly entityType: string;
  readonly action: string;
  readonly function?: string | undefined;
  readonly reason?: '' | 'optional' | 'required' | undefined;
  readonly module: string;
  readonly moduleEnabled: boolean;
}

export interface CatalogTrigger {
  readonly type: string;
  readonly eventName?: string | undefined;
  readonly label: string;
  readonly category: 'trigger' | 'erp';
  readonly module?: string | undefined;
  readonly moduleEnabled: boolean;
}

export interface CatalogEdgeFunction {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly active: boolean;
  readonly scriptSha256: string;
  readonly updatedAt: string;
}

export interface CatalogRuleSummary {
  readonly key: string;
  readonly title: string;
  readonly description: string;
  readonly module: string;
  readonly moduleEnabled: boolean;
  readonly kind: string;
  readonly representation: string;
  readonly source: string;
  readonly published: boolean;
  readonly hasUnpublishedChanges: boolean;
  /** The facts it decides on. */
  readonly asks: readonly FieldChoice[];
  /** What the rule answers, for the steps after the one that asks it. */
  readonly answers: readonly FieldChoice[];
  /** The record types it is linked to. */
  readonly entities: readonly string[];
  /** Where a rule the company put on a record or an action stands. */
  readonly hook?: CatalogRuleHook | undefined;
}

export interface CatalogRuleHook {
  /** "When a sales order is created" */
  readonly when: string;
  readonly entity: string;
  readonly moment: string;
  readonly function: string;
}

/** What a kind of step does, in the words of the server. */
export interface CatalogStepType {
  readonly name: string;
  readonly description: string;
}

export interface AutomationCatalog {
  readonly stepTypes: Readonly<Record<string, CatalogStepType>>;
  readonly entities: readonly CatalogEntity[];
  readonly actions: readonly CatalogLifecycleAction[];
  readonly triggers: readonly CatalogTrigger[];
  readonly rules: readonly CatalogRuleSummary[];
  readonly decisionTables: readonly CompanyDecisionTableSummary[];
  readonly edgeFunctions: readonly CatalogEdgeFunction[];
  readonly modules: Readonly<Record<string, boolean>>;
  readonly generatedAt: string;
}

export interface GraphDependencies {
  readonly rules: readonly { readonly key: string; readonly nodeId?: string }[];
  readonly decisionTables: readonly { readonly key: string; readonly nodeId?: string }[];
  readonly edgeFunctions: readonly { readonly key: string; readonly nodeId?: string }[];
  readonly entities: readonly { readonly key: string; readonly nodeId?: string }[];
  readonly lifecycles: readonly {
    readonly entityType: string;
    readonly action: string;
    readonly nodeId?: string;
  }[];
  readonly events: readonly {
    readonly eventName: string;
    readonly entityType?: string;
    readonly nodeId?: string;
  }[];
  readonly modules: readonly string[];
}

/** What a field of a rule holds, as a field of a record would; nothing for one nobody described. */
function fieldKind(kind: RuleFieldKind): FieldKind | undefined {
  if (isFieldKind(kind)) return kind;
  if (kind === 'any') return undefined;
  return kind === 'role' ? 'text' : 'data';
}

function schemaFields(schema: unknown): FieldChoice[] {
  return schemaRuleFields(schema).map(({ path, label, kind, record: target, options }) => ({
    name: path,
    label,
    kind: fieldKind(kind),
    ...(target ? { record: target } : {}),
    ...(options ? { options: options.map((option) => option.value) } : {}),
  }));
}

function parseHook(raw: unknown): CatalogRuleHook | undefined {
  const hook = record(raw);
  const when = text(hook['when']);
  return when
    ? {
        when,
        entity: text(hook['entity']),
        moment: text(hook['moment']),
        function: text(hook['function']),
      }
    : undefined;
}

function parseTableSummary(raw: unknown): CompanyDecisionTableSummary | null {
  const row = record(raw);
  const id = text(row['id']);
  if (!id) return null;
  const cols = (v: unknown) =>
    objects<Record<string, unknown>>(v)
      .map((c) => ({ field: text(c['field']), name: text(c['name']) }))
      .filter((c) => c.field);
  return {
    id,
    logicKey: text(row['logicKey']),
    name: text(row['name']) || text(row['logicKey']) || id,
    description: text(row['description']),
    draftStatus: text(row['draftStatus']) || 'draft',
    published: row['published'] === true,
    hasUnpublishedChanges: row['hasUnpublishedChanges'] === true,
    isCustom: row['isCustom'] === true || text(row['logicKey']).startsWith('custom.'),
    publishedRevisionId: text(row['publishedRevisionId']),
    version: typeof row['version'] === 'number' ? row['version'] : null,
    inputs: cols(row['inputs']),
    outputs: cols(row['outputs']),
    updatedAt: text(row['updatedAt']),
  };
}

export function parseAutomationCatalog(raw: unknown): AutomationCatalog {
  const data = record(raw);
  const modulesRaw = record(data['modules']);
  const modules: Record<string, boolean> = {};
  for (const [key, val] of Object.entries(modulesRaw)) {
    modules[key] = val !== false;
  }
  return {
    stepTypes: Object.fromEntries(
      objects<Record<string, unknown>>(data['nodes'])
        .filter((node) => text(node['type']))
        .map((node) => [
          text(node['type']),
          { name: text(node['name']), description: text(node['description']) },
        ]),
    ),
    entities: objects<Record<string, unknown>>(data['entities'])
      .map((e) => ({
        type: text(e['type']),
        module: text(e['module']),
        moduleEnabled: e['moduleEnabled'] !== false,
        readable: e['readable'] !== false,
        creatable: e['creatable'] === true,
        updatable: e['updatable'] === true,
        deletable: e['deletable'] === true,
        ...(e['announced'] === true ? { announced: true } : {}),
      }))
      .filter((e) => e.type),
    actions: objects<Record<string, unknown>>(data['actions'])
      .map((a) => ({
        entityType: text(a['entityType']),
        action: text(a['action']),
        ...(text(a['function']) ? { function: text(a['function']) } : {}),
        reason:
          a['reason'] === 'required'
            ? ('required' as const)
            : a['reason'] === 'optional'
              ? ('optional' as const)
              : ('' as const),
        module: text(a['module']),
        moduleEnabled: a['moduleEnabled'] !== false,
      }))
      .filter((a) => a.entityType && a.action),
    triggers: objects<Record<string, unknown>>(data['triggers']).map((t) => ({
      type: text(t['type']),
      ...(text(t['eventName']) ? { eventName: text(t['eventName']) } : {}),
      label: text(t['label']) || text(t['eventName']) || text(t['type']),
      category: t['category'] === 'erp' ? ('erp' as const) : ('trigger' as const),
      ...(text(t['module']) ? { module: text(t['module']) } : {}),
      moduleEnabled: t['moduleEnabled'] !== false,
    })),
    rules: objects<Record<string, unknown>>(data['rules'])
      .map((r) => ({
        key: text(r['key']),
        title: text(r['title']) || text(r['key']),
        description: text(r['description']),
        module: text(r['module']),
        moduleEnabled: r['moduleEnabled'] !== false,
        kind: text(r['kind']) || 'logic',
        representation: text(r['representation']) || 'table',
        source: text(r['source']),
        published: r['published'] === true,
        hasUnpublishedChanges: r['hasUnpublishedChanges'] === true,
        asks: schemaFields(r['inputSchema']),
        answers: schemaFields(r['outputSchema']),
        entities: taggedEntities(r['tags']),
        hook: parseHook(r['hook']),
      }))
      .filter((r) => r.key),
    decisionTables: objects<unknown>(data['decisionTables'])
      .map(parseTableSummary)
      .filter((t): t is CompanyDecisionTableSummary => t !== null),
    edgeFunctions: objects<Record<string, unknown>>(data['edgeFunctions'])
      .map((f) => ({
        id: text(f['id']),
        name: text(f['name']),
        description: text(f['description']),
        active: f['active'] === true,
        scriptSha256: text(f['scriptSha256']),
        updatedAt: text(f['updatedAt']),
      }))
      .filter((f) => f.name),
    modules,
    generatedAt: text(data['generatedAt']),
  };
}

export async function fetchAutomationCatalog(signal?: AbortSignal): Promise<AutomationCatalog> {
  return parseAutomationCatalog(unwrapData(await erpRequest(tenantPath('/catalog'), { signal })));
}

export function useAutomationCatalog() {
  return useErpResource(AUTOMATION_CATALOG_KEY, fetchAutomationCatalog);
}

/** For `useAutomationChangeSync` on a page that lists workflows: reads them again when one changed elsewhere. */
export function refreshWorkflows({ kind }: AutomationChangeEvent): void {
  if (kind === 'workflow' || kind === 'module') invalidateErpResources(WORKFLOWS_KEY);
}

export async function fetchWorkflowDependencies(
  workflowId: string,
  signal?: AbortSignal,
): Promise<GraphDependencies> {
  const raw = record(
    unwrapData(
      await erpRequest(tenantPath(`/workflows/${encodeURIComponent(workflowId)}/dependencies`), {
        signal,
      }),
    ),
  );
  return {
    rules: objects<Record<string, unknown>>(raw['rules']).map((r) => ({
      key: text(r['key']),
      nodeId: text(r['nodeId']),
    })),
    decisionTables: objects<Record<string, unknown>>(raw['decisionTables']).map((t) => ({
      key: text(t['key']),
      nodeId: text(t['nodeId']),
    })),
    edgeFunctions: objects<Record<string, unknown>>(raw['edgeFunctions']).map((f) => ({
      key: text(f['key']),
      nodeId: text(f['nodeId']),
    })),
    entities: objects<Record<string, unknown>>(raw['entities']).map((e) => ({
      key: text(e['key']),
      nodeId: text(e['nodeId']),
    })),
    lifecycles: objects<Record<string, unknown>>(raw['lifecycles']).map((l) => ({
      entityType: text(l['entityType']),
      action: text(l['action']),
      nodeId: text(l['nodeId']),
    })),
    events: objects<Record<string, unknown>>(raw['events']).map((ev) => ({
      eventName: text(ev['eventName']),
      entityType: text(ev['entityType']),
      nodeId: text(ev['nodeId']),
    })),
    modules: Array.isArray(raw['modules']) ? raw['modules'].map(String) : [],
  };
}

export interface PublishWorkflowOutcome {
  readonly workflow: WorkflowDocument;
  readonly revisionStatus: string;
  readonly revisionNumber: number | null;
}

/** Publishes the stored draft. `version` is the one shown here: another one is refused as a conflict. */
export async function publishWorkflow(
  id: string,
  version: string,
): Promise<PublishWorkflowOutcome> {
  const raw = record(
    unwrapData(
      await erpRequest(tenantPath(`/workflows/${encodeURIComponent(id)}/publish`), {
        method: 'POST',
        body: { version },
      }),
    ),
  );
  const rev = record(raw['revision']);
  return {
    workflow: parseWorkflowDocument(raw['workflow']),
    revisionStatus: text(rev['status']),
    revisionNumber: typeof rev['revisionNumber'] === 'number' ? rev['revisionNumber'] : null,
  };
}
