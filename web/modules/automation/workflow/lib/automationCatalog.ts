import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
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
import { objects, record, text } from './value';
import { parseWorkflowDocument, tenantPath, type WorkflowDocument } from './workflowApi';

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
}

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
  readonly inputProperties: readonly string[];
  readonly outputProperties: readonly string[];
}

export interface AutomationCatalog {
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

function schemaPropertyNames(schema: unknown): string[] {
  const props = record(record(schema)['properties']);
  return Object.keys(props);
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
    entities: objects<Record<string, unknown>>(data['entities'])
      .map((e) => ({
        type: text(e['type']),
        module: text(e['module']),
        moduleEnabled: e['moduleEnabled'] !== false,
        readable: e['readable'] !== false,
        creatable: e['creatable'] === true,
        updatable: e['updatable'] === true,
        deletable: e['deletable'] === true,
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
        inputProperties: schemaPropertyNames(r['inputSchema']),
        outputProperties: schemaPropertyNames(r['outputSchema']),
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

export async function publishWorkflow(
  id: string,
  changeSummary?: string,
): Promise<PublishWorkflowOutcome> {
  const body = changeSummary ? { changeSummary } : {};
  const raw = record(
    unwrapData(
      await erpRequest(tenantPath(`/workflows/${encodeURIComponent(id)}/publish`), {
        method: 'POST',
        body,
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
