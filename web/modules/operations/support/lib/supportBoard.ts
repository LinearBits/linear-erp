import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import type { ErpEntityField, ErpRecord, ErpTone } from '@erp/kit/entity';

/**
 * The support desk board (linear-erp tickets / cases hub): a ticket or a case
 * moves open → escalated (`pending`) → resolved → closed, and only through
 * the escalate, resolve and close functions.
 */
export const SUPPORT_COLUMNS: readonly { id: string; title: string; tone: ErpTone }[] = [
  { id: 'open', title: 'Open', tone: 'warn' },
  { id: 'pending', title: 'Escalated', tone: 'accent' },
  { id: 'resolved', title: 'Resolved', tone: 'good' },
  { id: 'closed', title: 'Closed', tone: 'neutral' },
];

/** The columns that hold finished work. */
export const FINISHED_COLUMNS: ReadonlySet<string> = new Set(['resolved', 'closed']);

type SupportStep = 'escalate' | 'resolve' | 'close';

export const STEP_LABEL: Readonly<Record<SupportStep, string>> = {
  escalate: 'Escalate',
  resolve: 'Resolve',
  close: 'Close',
};
export const STEP_DONE: Readonly<Record<SupportStep, string>> = {
  escalate: 'Escalated',
  resolve: 'Resolved',
  close: 'Closed',
};

export interface SupportMove {
  readonly step: SupportStep;
  /** Resolve asks how it was resolved; close takes an optional note. */
  readonly reason: 'required' | 'optional' | null;
}

/** The step that moves a record from `from` to `to`, or null when none does. */
export function supportMove(from: string, to: string): SupportMove | null {
  const open = from === 'open' || from === 'pending';
  if (from === 'open' && to === 'pending') return { step: 'escalate', reason: null };
  if (open && to === 'resolved') return { step: 'resolve', reason: 'required' };
  if ((open || from === 'resolved') && to === 'closed')
    return { step: 'close', reason: 'optional' };
  return null;
}

export interface SupportKind {
  readonly id: 'tickets' | 'cases';
  readonly entity: 'Ticket' | 'SupportCase';
  readonly label: string;
  readonly noun: string;
  readonly surface: string;
  readonly resource: string;
  readonly backendModule: 'tickets' | 'support';
  readonly numberField: 'ticket_number' | 'case_number';
  readonly fns: Readonly<Record<SupportStep, string>>;
}

export const SUPPORT_KINDS: readonly SupportKind[] = [
  {
    id: 'tickets',
    entity: 'Ticket',
    label: 'Tickets',
    noun: 'Ticket',
    surface: 'tickets',
    resource: 'tickets',
    backendModule: 'tickets',
    numberField: 'ticket_number',
    fns: { escalate: 'escalateTicket', resolve: 'resolveTicket', close: 'closeTicket' },
  },
  {
    id: 'cases',
    entity: 'SupportCase',
    label: 'Cases',
    noun: 'Case',
    surface: 'cases',
    resource: 'supportcases',
    backendModule: 'support',
    numberField: 'case_number',
    fns: {
      escalate: 'escalateSupportCase',
      resolve: 'resolveSupportCase',
      close: 'closeSupportCase',
    },
  },
];

/** Whether a backend module is on; without enablement data every screen shows and the server decides. */
export function backendOn(enabled: ReadonlySet<string> | undefined, module: string): boolean {
  return !enabled || enabled.size === 0 || enabled.has(module);
}

/** The desks (tickets, then cases) that are on and that the viewer may `view` or `create`. */
export function supportKindsFor(
  enabled: ReadonlySet<string> | undefined,
  can: (permission: string) => boolean,
  action: 'view' | 'create',
): SupportKind[] {
  return SUPPORT_KINDS.filter(
    (kind) => backendOn(enabled, kind.backendModule) && can(`${kind.resource}:${action}`),
  );
}

/** The fields the desk and the queue read for every record. */
export function supportFields(kind: SupportKind): string[] {
  return [
    'id',
    kind.numberField,
    'subject',
    'status',
    'priority',
    'customer_id',
    'assigned_to_id',
    'opened_at',
    'created_at',
    'resolved_at',
  ];
}

/** Customer and assignee, for their names on cards and rows. */
export const SUPPORT_REFS: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
  { key: 'assigned_to_id', label: 'Assigned to', type: 'ref', refEntity: 'User' },
];

/** Where a record opens: a ticket as its conversation, a case on its list. */
export function supportRecordPath(kind: SupportKind, id: string): string {
  return kind.id === 'tickets'
    ? `${erpModulePath('support', 'ticket')}?id=${encodeURIComponent(id)}`
    : `${erpModulePath('support', kind.surface)}?record=${encodeURIComponent(id)}`;
}

/** The function payload for a step: the record id, and the reason as `resolution`. */
export function supportStepPayload(record: ErpRecord, reason: string): Record<string, unknown> {
  const note = reason.trim();
  return { id: record.id, ...(note ? { resolution: note } : {}) };
}

function openedAt(record: ErpRecord): number | null {
  for (const key of ['opened_at', 'created_at']) {
    const at = Date.parse(String(record[key] ?? ''));
    if (Number.isFinite(at)) return at;
  }
  return null;
}

/** "3 h", "2 d" since the record was opened; empty when unknown. */
export function ageLabel(record: ErpRecord, now: number = Date.now()): string {
  const at = openedAt(record);
  if (at === null) return '';
  const hours = Math.max(0, Math.floor((now - at) / 3_600_000));
  if (hours < 1) return 'now';
  if (hours < 48) return `${hours} h`;
  return `${Math.floor(hours / 24)} d`;
}

export interface SupportStats {
  readonly open: number;
  readonly escalated: number;
  readonly urgent: number;
  /** Open or escalated for more than two days. */
  readonly stale: number;
  readonly resolved: number;
  readonly closed: number;
  /**
   * The open and escalated items split so each counts once: stale first,
   * then urgent (high or urgent priority), the rest normal. They add up to
   * open + escalated, which `urgent` and `stale` (overlapping) do not.
   */
  readonly load: { readonly normal: number; readonly urgent: number; readonly stale: number };
  /** Median hours from opened to resolved, among resolved records with both times. */
  readonly medianResolveHours: number | null;
}

/** The median time to resolve: minutes under an hour, whole hours from there. */
export function resolveTimeLabel(hours: number | null): string {
  if (hours === null) return '—';
  const minutes = Math.round(hours * 60);
  return minutes < 60 ? `${formatCount(minutes)} min` : `${formatCount(hours)} h`;
}

const STALE_MS = 2 * 86_400_000;

export function needsAttention(record: ErpRecord, now: number) {
  const active = record['status'] === 'open' || record['status'] === 'pending';
  const priority = String(record['priority'] ?? '').toLowerCase();
  const at = openedAt(record);
  return {
    urgent: active && (priority === 'urgent' || priority === 'high'),
    stale: active && at !== null && now - at > STALE_MS,
  };
}

export function supportStats(
  records: readonly ErpRecord[],
  now: number = Date.now(),
): SupportStats {
  let open = 0;
  let escalated = 0;
  let urgent = 0;
  let stale = 0;
  let resolved = 0;
  let closed = 0;
  const load = { normal: 0, urgent: 0, stale: 0 };
  const durations: number[] = [];
  for (const record of records) {
    const status = String(record['status'] ?? '').toLowerCase();
    const active = status === 'open' || status === 'pending';
    if (status === 'open') open++;
    if (status === 'pending') escalated++;
    if (status === 'resolved') resolved++;
    if (status === 'closed') closed++;
    if (active) {
      const { urgent: isUrgent, stale: isStale } = needsAttention(record, now);
      if (isUrgent) urgent++;
      if (isStale) stale++;
      if (isStale) load.stale++;
      else if (isUrgent) load.urgent++;
      else load.normal++;
    }
    const start = openedAt(record);
    const end = Date.parse(String(record['resolved_at'] ?? ''));
    if (start !== null && Number.isFinite(end) && end >= start)
      durations.push((end - start) / 3_600_000);
  }
  durations.sort((a, b) => a - b);
  const mid = durations.length >> 1;
  const median =
    durations.length === 0
      ? null
      : durations.length % 2
        ? durations[mid]!
        : (durations[mid - 1]! + durations[mid]!) / 2;
  return { open, escalated, urgent, stale, resolved, closed, load, medianResolveHours: median };
}
