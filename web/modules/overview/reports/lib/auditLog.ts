import { erpModulePath } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import type { ErpTone } from '@erp/kit/entity';

/**
 * The audit trail (linear-erp AuditLogs): who did what to which record, and
 * for a change, every field's value before and after. The ERP writes a
 * change's diff to `changes` as `[{ field, old_value, new_value }]`; older
 * rows keep the written values in `metadata` only.
 */

type Row = Readonly<Record<string, unknown>>;

/** The columns the list reads; the detail sheet loads the whole entry. */
export const AUDIT_LIST_FIELDS = [
  'id',
  'created_at',
  'action',
  'entity_type',
  'entity_name',
  'entity_id',
  'user_id',
  'user_name',
  'user_email',
  'actor_id',
  'role_type',
  'status',
  'severity',
  'impersonator_id',
] as const;

export const AUDIT_SEARCH_FIELDS = ['user_email', 'action', 'entity_type', 'entity_name'] as const;

/** Quick views: a filter on indexed fields (`action`, `severity`, `status`). */
export const AUDIT_VIEWS = [
  { value: 'all', label: 'All', filter: {} },
  { value: 'create', label: 'Created', filter: { action: 'create' }, tone: 'good' },
  { value: 'update', label: 'Changed', filter: { action: 'update' }, tone: 'accent' },
  { value: 'delete', label: 'Deleted', filter: { action: 'delete' }, tone: 'bad' },
  { value: 'failed', label: 'Failed', filter: { status: 'failed' }, tone: 'bad' },
  {
    value: 'serious',
    label: 'High severity',
    filter: { severity: { $in: ['high', 'critical'] } },
    tone: 'warn',
  },
] as const satisfies readonly {
  value: string;
  label: string;
  filter: Readonly<Record<string, unknown>>;
  tone?: ErpTone;
}[];

export type AuditView = (typeof AUDIT_VIEWS)[number]['value'];

export function isAuditView(value: unknown): value is AuditView {
  return AUDIT_VIEWS.some((v) => v.value === value);
}

export function auditViewFilter(view: AuditView): Readonly<Record<string, unknown>> {
  return AUDIT_VIEWS.find((v) => v.value === view)?.filter ?? {};
}

export const AUDIT_PERIODS = [
  { value: '24h', label: '24 hours', hours: 24 },
  { value: '7d', label: '7 days', hours: 24 * 7 },
  { value: '30d', label: '30 days', hours: 24 * 30 },
  { value: 'all', label: 'All', hours: 0 },
] as const;

export type AuditPeriod = (typeof AUDIT_PERIODS)[number]['value'];

export const DEFAULT_AUDIT_PERIOD: AuditPeriod = '7d';

export function isAuditPeriod(value: unknown): value is AuditPeriod {
  return AUDIT_PERIODS.some((p) => p.value === value);
}

/** `created_at` from the period's start; empty for all time. */
export function auditPeriodFilter(period: AuditPeriod, now: Date): Record<string, unknown> {
  const hours = AUDIT_PERIODS.find((p) => p.value === period)?.hours ?? 0;
  if (hours <= 0) return {};
  return { created_at: { $gte: new Date(now.getTime() - hours * 3_600_000).toISOString() } };
}

/** A trimmed string field, or '' for anything else. */
export function auditText(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

const text = auditText;

/** "Succeeded", "Failed", "Warning": how an entry's action turned out. */
export function resultLabel(status: unknown): string {
  return text(status) === 'success' ? 'Succeeded' : actionLabel(status);
}

/** "Created", "Changed", "Voided sale" … */
export function actionLabel(action: unknown): string {
  const raw = text(action);
  switch (raw.toLowerCase()) {
    case 'create':
      return 'Created';
    case 'update':
    case 'edit':
      return 'Changed';
    case 'delete':
      return 'Deleted';
    case 'enable':
      return 'Switched on';
    case 'disable':
      return 'Switched off';
    case 'roll':
      return 'Replaced';
    case '':
      return 'Action';
    default:
      return humanize(raw.replace(/\./g, '_'));
  }
}

export function actionTone(action: unknown): ErpTone {
  const raw = text(action).toLowerCase();
  if (raw === 'create' || raw === 'approve' || raw === 'post' || raw === 'pay') return 'good';
  if (raw === 'update' || raw === 'edit' || raw === 'enable' || raw === 'roll') return 'accent';
  if (raw === 'delete' || raw === 'reject') return 'bad';
  if (raw.startsWith('void') || raw.includes('force') || raw === 'lock' || raw === 'disable')
    return 'warn';
  return 'neutral';
}

/** Who did it: the name, else the email, else the system. */
export function actorName(row: Row): string {
  const actor = text(row['actor_id']) || text(row['user_id']);
  return (
    text(row['user_name']) ||
    text(row['user_email']) ||
    (actor === 'system' || !actor ? 'System' : `User ${actor.slice(0, 8)}`)
  );
}

/** Security settings, by the names their own screens use. */
const SECURITY_RECORDS: Readonly<Record<string, string>> = {
  ApiKey: 'API key',
  IPAllowlist: 'Address allow-list',
  SignInRules: 'Sign-in rules',
  SingleSignOn: 'Single sign-on',
  WorkspacePolicy: 'Workspace security',
};

/** "Invoice" from "invoice" or "SalesOrder" → "Sales order". */
export function recordTypeLabel(entityType: unknown): string {
  const raw = text(entityType);
  if (!raw) return 'Record';
  if (Object.hasOwn(SECURITY_RECORDS, raw)) return SECURITY_RECORDS[raw]!;
  const spaced = raw.replace(/([a-z0-9])([A-Z])/g, '$1 $2');
  return humanize(spaced.toLowerCase());
}

/** The screen a record type's records open on, for the "Open record" link. */
const RECORD_SURFACES: Readonly<Record<string, readonly [string, string]>> = {
  invoice: ['sales', 'invoices'],
  salesorder: ['sales', 'orders'],
  salesdelivery: ['sales', 'deliveries'],
  quotation: ['sales', 'quotations'],
  sale: ['pos', 'sales'],
  customer: ['customers', 'directory'],
  product: ['catalog', 'products'],
  productvariant: ['catalog', 'variants'],
  category: ['catalog', 'categories'],
  purchaseorder: ['purchasing', 'orders'],
  vendor: ['purchasing', 'suppliers'],
  employee: ['hr', 'employees'],
  leaverequest: ['hr', 'leave-requests'],
  payrollrun: ['payroll', 'runs'],
  warehouse: ['inventory', 'warehouses'],
  return: ['returns', 'refunds'],
  customersubscription: ['subscriptions', 'customers'],
  ticket: ['support', 'tickets'],
};

export function recordLink(entityType: unknown, entityId: unknown): string | null {
  const key = text(entityType)
    .toLowerCase()
    .replace(/[_\s-]/g, '');
  const id = text(entityId);
  const surface = RECORD_SURFACES[key];
  if (!surface || !id) return null;
  return `${erpModulePath(surface[0], surface[1])}?record=${encodeURIComponent(id)}`;
}

/* ── Values and diffs ──────────────────────────────────────────────────── */

/** Bookkeeping fields every row carries; a diff of them says nothing. */
const QUIET_FIELDS = new Set([
  'id',
  'tenant_id',
  'company_id',
  'created_at',
  'updated_at',
  'created_by',
  'created_by_id',
  'updated_by',
  'updated_by_id',
  'version',
  '__if_updated_at',
]);

/** A stored value as one line: "—" for nothing, Yes/No, JSON for structures. */
export function formatAuditValue(value: unknown, max = 160): string {
  if (value === null || value === undefined || value === '') return '—';
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  if (typeof value === 'number') return Number.isFinite(value) ? String(value) : '—';
  const out = typeof value === 'string' ? value : JSON.stringify(value);
  return out.length > max ? `${out.slice(0, max - 1)}…` : out;
}

interface AuditChange {
  readonly field: string;
  readonly label: string;
  readonly before: string;
  readonly after: string;
}

interface AuditValue {
  readonly field: string;
  readonly label: string;
  readonly value: string;
}

export type AuditDiff =
  | { readonly kind: 'diff'; readonly changes: readonly AuditChange[] }
  | { readonly kind: 'values'; readonly values: readonly AuditValue[] }
  | { readonly kind: 'none' };

function parseJson(value: unknown): unknown {
  if (typeof value !== 'string') return value;
  try {
    return JSON.parse(value) as unknown;
  } catch {
    return value;
  }
}

const fieldLabel = (field: string) => humanize(field);

function change(field: string, before: unknown, after: unknown): AuditChange {
  return {
    field,
    label: fieldLabel(field),
    before: formatAuditValue(before),
    after: formatAuditValue(after),
  };
}

/**
 * What an entry changed. `changes` may be the ERP's list of
 * `{ field, old_value, new_value }`, a map of `field → { old, new }`, or
 * `{ before, after }`; without one, the values a create or delete recorded in
 * `metadata` are listed instead.
 */
export function auditDiff(entry: Row): AuditDiff {
  const changes = parseJson(entry['changes']);
  const out: AuditChange[] = [];
  if (Array.isArray(changes)) {
    for (const item of changes as unknown[]) {
      if (!item || typeof item !== 'object') continue;
      const c = item as Row;
      const field = text(c['field']);
      if (!field || QUIET_FIELDS.has(field)) continue;
      out.push(change(field, c['old_value'] ?? c['old'], c['new_value'] ?? c['new']));
    }
  } else if (changes && typeof changes === 'object') {
    const map = changes as Row;
    const before = map['before'];
    const after = map['after'];
    if (before && after && typeof before === 'object' && typeof after === 'object') {
      const b = before as Row;
      const a = after as Row;
      for (const field of new Set([...Object.keys(b), ...Object.keys(a)])) {
        if (QUIET_FIELDS.has(field)) continue;
        if (JSON.stringify(b[field]) === JSON.stringify(a[field])) continue;
        out.push(change(field, b[field], a[field]));
      }
    } else {
      for (const [field, value] of Object.entries(map)) {
        if (QUIET_FIELDS.has(field) || !value || typeof value !== 'object') continue;
        const v = value as Row;
        if (!('old' in v || 'new' in v || 'old_value' in v || 'new_value' in v)) continue;
        out.push(change(field, v['old_value'] ?? v['old'], v['new_value'] ?? v['new']));
      }
    }
  }
  if (out.length > 0) {
    return { kind: 'diff', changes: out.sort((x, y) => x.label.localeCompare(y.label)) };
  }
  const metadata = parseJson(entry['metadata']);
  if (metadata && typeof metadata === 'object' && !Array.isArray(metadata)) {
    const values = Object.entries(metadata as Row)
      .filter(
        ([field, value]) =>
          !QUIET_FIELDS.has(field) && value !== null && value !== undefined && value !== '',
      )
      .map(([field, value]) => ({
        field,
        label: fieldLabel(field),
        value: formatAuditValue(value),
      }))
      .sort((x, y) => x.label.localeCompare(y.label));
    if (values.length > 0) return { kind: 'values', values };
  }
  return { kind: 'none' };
}

export interface PermissionChange {
  readonly resource: string;
  readonly actions: string;
}

/** A role change's `permission_changes`: `{ added: {resource: actions}, removed: {...} }`. */
export function permissionChanges(raw: unknown): {
  readonly added: readonly PermissionChange[];
  readonly removed: readonly PermissionChange[];
} {
  const value = parseJson(raw);
  const side = (key: 'added' | 'removed'): PermissionChange[] => {
    const part = value && typeof value === 'object' ? (value as Row)[key] : null;
    if (!part || typeof part !== 'object') return [];
    return Object.entries(part as Row).map(([resource, actions]) => ({
      resource: humanize(resource),
      actions: Array.isArray(actions)
        ? actions.map(String).join(', ')
        : actions && typeof actions === 'object'
          ? Object.entries(actions as Row)
              .filter(([, on]) => on === true)
              .map(([a]) => a)
              .join(', ') || formatAuditValue(actions)
          : formatAuditValue(actions),
    }));
  };
  return { added: side('added'), removed: side('removed') };
}

/* ── Time and export ───────────────────────────────────────────────────── */

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });

/** "5 minutes ago", "yesterday", "3 days ago". */
export function timeAgo(at: unknown, now: Date): string {
  const t = Date.parse(text(at));
  if (Number.isNaN(t)) return '';
  const seconds = Math.round((t - now.getTime()) / 1000);
  const abs = Math.abs(seconds);
  if (abs < 45) return 'just now';
  if (abs < 3600) return relative.format(Math.round(seconds / 60), 'minute');
  if (abs < 86_400) return relative.format(Math.round(seconds / 3600), 'hour');
  if (abs < 86_400 * 30) return relative.format(Math.round(seconds / 86_400), 'day');
  return relative.format(Math.round(seconds / (86_400 * 30)), 'month');
}

export const AUDIT_CSV_HEADER = [
  'When',
  'User',
  'Email',
  'Action',
  'Record type',
  'Record',
  'Record ID',
  'Result',
  'Severity',
  'Role',
] as const;

export function auditCsvRows(rows: readonly Row[]): string[][] {
  return rows.map((row) => [
    text(row['created_at']),
    actorName(row),
    text(row['user_email']),
    text(row['action']),
    text(row['entity_type']),
    text(row['entity_name']),
    text(row['entity_id']),
    text(row['status']),
    text(row['severity']),
    text(row['role_type']),
  ]);
}
