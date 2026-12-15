import { erpModulePath } from '@erp/erpPaths';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';

/**
 * The workspace's business rules and workflows as the rest of the ERP finds
 * them: the ⌘K palette, a record's automations sheet, and a module's pages
 * link to a rule in the Rules Studio and to a workflow in its designer. Both
 * lists can be narrowed to the ones linked to an entity type.
 */

export interface RuleIndexEntry {
  readonly key: string;
  readonly title: string;
  readonly module: string;
  readonly description: string;
}

export interface WorkflowIndexEntry {
  readonly id: string;
  readonly name: string;
  readonly enabled: boolean;
  readonly trigger: string;
}

/** Where a rule opens in the Rules Studio, on one of its tabs. */
export function ruleStudioPath(
  key: string,
  tab?: 'tables' | 'simulator' | 'revisions' | 'switches',
): string {
  const query = new URLSearchParams({ rule: key });
  if (tab) query.set('tab', tab);
  return `${erpModulePath('workflow', 'logic-studio')}?${query.toString()}`;
}

/** Where a workflow opens in its designer. */
export const workflowDesignerPath = (id: string): string =>
  erpModulePath('workflow', `canvas/${encodeURIComponent(id)}`);

function tenantWorkflowPath(tail: string): string | null {
  const sel = currentSelection();
  if (!sel) return null;
  return `/api/v1/workflow/tenants/${encodeURIComponent(sel.tenantId)}${tail}`;
}

const text = (value: unknown): string => (typeof value === 'string' ? value : '');

function listOf(raw: unknown, field: string): Record<string, unknown>[] {
  const list = Array.isArray(raw)
    ? raw
    : raw && typeof raw === 'object'
      ? (raw as Record<string, unknown>)[field]
      : null;
  return Array.isArray(list)
    ? list.filter((item): item is Record<string, unknown> => !!item && typeof item === 'object')
    : [];
}

/** The business rules (`GET logic/catalog`), optionally only those linked to `entityType`. */
export async function fetchRuleIndex(
  signal?: AbortSignal,
  entityType?: string,
): Promise<RuleIndexEntry[]> {
  const path = tenantWorkflowPath('/logic/catalog');
  if (!path) return [];
  const raw = unwrapData<unknown>(
    await erpRequest(path, { query: entityType ? { entityType } : {}, signal }),
  );
  return listOf(raw, 'entries')
    .map((r) => {
      const key = text(r['key']) || text(r['logic_key']);
      return {
        key,
        title: text(r['title']) || text(r['name']) || key,
        module: text(r['module']) || text(r['domain']),
        description: text(r['description']),
      };
    })
    .filter((r) => r.key !== '');
}

/** The workflows (`GET canvas/documents?kind=workflow`), optionally only those for `entityType`. */
export async function fetchWorkflowIndex(
  signal?: AbortSignal,
  entityType?: string,
): Promise<WorkflowIndexEntry[]> {
  const path = tenantWorkflowPath('/canvas/documents');
  if (!path) return [];
  const raw = unwrapData<unknown>(
    await erpRequest(path, {
      query: { kind: 'workflow', ...(entityType ? { entityType } : {}) },
      signal,
    }),
  );
  return listOf(raw, 'documents')
    .map((d) => ({
      id: text(d['id']),
      name: text(d['name']) || 'Workflow',
      enabled: d['enabled'] === true,
      trigger: text(d['trigger']) || 'manual',
    }))
    .filter((d) => d.id !== '');
}

/**
 * A business rule the company published that decided part of a record, as
 * the record stores it (`raw_payload.logic_applied`): the rule, the tier its
 * published version came from, the company's revision number, and the outcome.
 */
export interface RecordDecision {
  readonly key: string;
  readonly source: string;
  readonly revision: number;
  readonly outcome: string;
}

function payloadOf(record: unknown): Record<string, unknown> {
  const raw =
    record && typeof record === 'object'
      ? (record as Record<string, unknown>)['raw_payload']
      : null;
  if (typeof raw === 'string') {
    try {
      const parsed: unknown = JSON.parse(raw);
      return parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : {};
    } catch {
      return {};
    }
  }
  return raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
}

/** The rule decisions a record carries, in the order they were made. */
export function recordDecisions(record: unknown): RecordDecision[] {
  return listOf(payloadOf(record)['logic_applied'], 'decisions')
    .map((d) => ({
      key: text(d['key']),
      source: text(d['source']),
      revision: typeof d['revision'] === 'number' ? d['revision'] : 0,
      outcome: text(d['outcome']),
    }))
    .filter((d) => d.key !== '');
}
