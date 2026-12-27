import { erpModulePath } from '@erp/erpPaths';
import { storedItems } from '@erp/kit/rows';
import { callErpFunction, erpRequest, listEntities } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';

export {
  newRulePath,
  newWorkflowPath,
  ruleStudioPath,
  workflowDesignerPath,
  workflowRunPath,
} from './automationPaths';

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
  /** Whose version runs: the company's own, the workspace's, or the one built in. */
  readonly source: 'company' | 'tenant' | 'platform';
  readonly published: boolean;
  /** The company's draft differs from what runs, or was never published. */
  readonly unpublishedChanges: boolean;
  /** The record types it is linked to. */
  readonly entities: readonly string[];
  /** Where a rule the company put on a record or an action stands, in words. */
  readonly when: string;
}

export interface WorkflowIndexEntry {
  readonly id: string;
  readonly name: string;
  readonly enabled: boolean;
  readonly trigger: string;
  readonly entity: string;
  readonly canChange: boolean;
  readonly lastRunStatus: string;
}

/** A moment in the life of a record, or an action, that a rule can stand before. */
export interface RulePlace {
  readonly key: string;
  readonly when: string;
}

export interface RecordPlace {
  readonly type: string;
  readonly title: string;
  readonly module: string;
  readonly moments: readonly RulePlace[];
}

export interface ActionPlace extends RulePlace {
  readonly module: string;
  /** The record type the action is about; empty when it is about none. */
  readonly record: string;
}

export interface RulePlaces {
  readonly records: readonly RecordPlace[];
  readonly actions: readonly ActionPlace[];
}

/** A path of the open workspace's workflow API; null without an open workspace. */
export function tenantWorkflowPath(tail: string): string | null {
  const sel = currentSelection();
  if (!sel) return null;
  return `/api/v1/workflow/tenants/${encodeURIComponent(sel.tenantId)}${tail}`;
}

const text = (value: unknown): string => (typeof value === 'string' ? value : '');

const ENTITY_TAG = 'entity:';

/** The record types in a list of tags: `entity:SalesOrder`, or one record of the type. */
function taggedEntities(tags: unknown): string[] {
  if (!Array.isArray(tags)) return [];
  const types = tags
    .filter((tag): tag is string => typeof tag === 'string' && tag.startsWith(ENTITY_TAG))
    .map((tag) => tag.slice(ENTITY_TAG.length).split(':')[0] ?? '');
  return [...new Set(types.filter(Boolean))];
}

function sourceOf(value: unknown): RuleIndexEntry['source'] {
  const source = text(value);
  if (source.startsWith('company')) return 'company';
  return source.startsWith('tenant') ? 'tenant' : 'platform';
}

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
      const hook = r['hook'];
      return {
        key,
        title: text(r['title']) || text(r['name']) || key,
        module: text(r['module']) || text(r['domain']),
        description: text(r['description']),
        source: sourceOf(r['source']),
        published: r['published'] === true,
        unpublishedChanges: r['hasUnpublishedChanges'] === true,
        entities: taggedEntities(r['tags']),
        when:
          hook && typeof hook === 'object' ? text((hook as Record<string, unknown>)['when']) : '',
      };
    })
    .filter((r) => r.key !== '');
}

/** Whether two spellings name one record type: rule keys and trigger events write them in lower case. */
export const sameRecordType = (a: string, b: string): boolean =>
  a.toLowerCase() === b.toLowerCase();

/** Every place a rule of the company's own can stand (`GET logic/places`), for the apps that are on. */
export async function fetchRulePlaces(signal?: AbortSignal): Promise<RulePlaces> {
  const path = tenantWorkflowPath('/logic/places');
  if (!path) return { records: [], actions: [] };
  const raw = unwrapData<unknown>(await erpRequest(path, { signal }));
  const place = (p: Record<string, unknown>): RulePlace => ({
    key: text(p['key']),
    when: text(p['when']),
  });
  return {
    records: listOf(raw, 'records').map((r) => ({
      type: text(r['type']),
      title: text(r['title']) || text(r['type']),
      module: text(r['module']),
      moments: listOf(r, 'moments').map(place),
    })),
    actions: listOf(raw, 'actions').map((a) => ({
      ...place(a),
      module: text(a['module']),
      record: text(a['record']),
    })),
  };
}

/** The built-in rules the workflow settings can turn off, each with its setting. */
const SWITCHED_RULES: Readonly<Record<string, string>> = {
  'pricing.resolve': 'pricing_rules',
  'promotions.apply': 'promotion_rules',
  'loyalty.calculate': 'loyalty_rules',
};

export const hasRuleSwitch = (ruleKey: string): boolean => Object.hasOwn(SWITCHED_RULES, ruleKey);

/** A rule the company made itself: on a record, an action, or a table of its own. Nothing stands in for it while it is off. */
export const isOwnRule = (rule: Pick<RuleIndexEntry, 'key'>): boolean =>
  /^(record|action|custom)\./.test(rule.key);

/** The rules whose switch in the workflow settings is off. */
export async function fetchSwitchedOffRules(signal?: AbortSignal): Promise<readonly string[]> {
  const info = await callErpFunction<Record<string, unknown> | null>(
    'getWorkflowSettingsInfo',
    {},
    signal,
  );
  return Object.entries(SWITCHED_RULES)
    .filter(([, setting]) => info?.[setting] === false)
    .map(([ruleKey]) => ruleKey);
}

export interface RuleState {
  /** Null when a switch decides it that could not be read. */
  readonly on: boolean | null;
  readonly note: string;
}

/** Whether a rule decides now, and in whose version. `switchedOff` is undefined until it is known. */
export function ruleState(
  rule: RuleIndexEntry,
  switchedOff: readonly string[] | undefined,
): RuleState {
  if (isOwnRule(rule)) {
    if (!rule.published) return { on: false, note: 'Not published, so it decides nothing' };
    return { on: true, note: rule.unpublishedChanges ? 'Has changes that are not published' : '' };
  }
  const draftOnly = rule.source === 'company' && !rule.published;
  const running = draftOnly || rule.published;
  const on = !hasRuleSwitch(rule.key)
    ? running
    : switchedOff
      ? running && !switchedOff.includes(rule.key)
      : null;
  if (draftOnly) return { on, note: 'Standard version; yours is not published' };
  if (rule.source === 'tenant') return { on, note: 'The workspace’s version' };
  if (rule.source === 'platform') return { on, note: 'Standard version' };
  return {
    on,
    note: rule.unpublishedChanges
      ? 'Your version, with changes that are not published'
      : 'Your version',
  };
}

/** The workflows (`GET canvas/documents?kind=workflow`), optionally only those for `entityType`, or for one record of it. */
export async function fetchWorkflowIndex(
  signal?: AbortSignal,
  entityType?: string,
  entityId?: string,
): Promise<WorkflowIndexEntry[]> {
  const path = tenantWorkflowPath('/canvas/documents');
  if (!path) return [];
  const raw = unwrapData<unknown>(
    await erpRequest(path, {
      query: {
        kind: 'workflow',
        ...(entityType ? { entityType } : {}),
        ...(entityType && entityId ? { entityId } : {}),
      },
      signal,
    }),
  );
  return listOf(raw, 'documents')
    .map((d) => {
      const lastRun = d['lastRun'];
      return {
        id: text(d['id']),
        name: text(d['name']) || 'Workflow',
        enabled: d['enabled'] === true,
        trigger: text(d['trigger']) || 'manual',
        entity: text(d['triggerEntityType']) || (taggedEntities(d['tags'])[0] ?? ''),
        canChange: d['canChange'] !== false,
        lastRunStatus:
          lastRun && typeof lastRun === 'object'
            ? text((lastRun as Record<string, unknown>)['status'])
            : '',
      };
    })
    .filter((d) => d.id !== '');
}

/**
 * What an approval chain approves (`ApprovalChain.record_type`), by the record
 * type it is about.
 */
export const APPROVED_RECORDS: Readonly<Record<string, readonly string[]>> = {
  Budget: ['budget'],
  Customer: ['customer_credit_limit'],
  Expense: ['expense'],
  Invoice: ['supplier_bill'],
  JournalEntry: ['journal_entry'],
  LeaveRequest: ['leave_request'],
  Payment: ['supplier_payment', 'customer_refund'],
  PayrollRun: ['payroll_run'],
  PurchaseOrder: ['purchase_order'],
  SalesOrder: ['sales_order'],
  StockAdjustment: ['stock_adjustment'],
  StockCount: ['stock_count'],
  Timesheet: ['timesheet'],
};

export interface ApprovalChainEntry {
  readonly id: string;
  readonly name: string;
  readonly recordType: string;
  readonly from: number | null;
  readonly upTo: number | null;
  readonly active: boolean;
  readonly steps: number;
}

const amountOf = (value: unknown): number | null => {
  const amount = typeof value === 'string' && value.trim() !== '' ? Number(value) : value;
  return typeof amount === 'number' && Number.isFinite(amount) ? amount : null;
};

const CHAIN_FIELDS = ['name', 'record_type', 'min_amount', 'max_amount', 'is_active', 'stages'];

/** The approval chains that approve these kinds of record; every chain without a list. */
export async function fetchApprovalChains(
  signal?: AbortSignal,
  recordTypes?: readonly string[],
): Promise<ApprovalChainEntry[]> {
  const page = await listEntities('ApprovalChain', {
    size: 100,
    sort: 'name',
    fields: CHAIN_FIELDS,
    filter: recordTypes ? { record_type: { $in: recordTypes } } : {},
    signal,
  });
  return page.items.map((chain) => ({
    id: String(chain.id),
    name: text(chain['name']) || 'Approval chain',
    recordType: text(chain['record_type']),
    from: amountOf(chain['min_amount']),
    upTo: amountOf(chain['max_amount']),
    active: chain['is_active'] === true,
    steps: storedItems(chain['stages']).length,
  }));
}

/** The record type a request of a kind (`purchase_order`) is about, when a chain can approve it. */
export const approvedRecord = (kind: string): string | undefined =>
  Object.keys(APPROVED_RECORDS).find((entity) => APPROVED_RECORDS[entity]?.includes(kind));

export const approvalChainPath = (id: string): string =>
  `${erpModulePath('workflow', 'approval-chains')}?${new URLSearchParams({ record: id }).toString()}`;

export const newApprovalChainPath = (): string =>
  `${erpModulePath('workflow', 'approval-chains')}?new=1`;

/** One app on the page that shows what happens by itself in every app. */
export const connectionsPath = (app: string): string =>
  `${erpModulePath('workflow', 'connections')}?${new URLSearchParams({ app }).toString()}`;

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
