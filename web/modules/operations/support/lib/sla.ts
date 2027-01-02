import type { ErpRecord } from '@erp/kit/entity';

/**
 * Service-level clocks for tickets and cases. When the backend evaluates
 * `support.sla_policy` and persists `raw_payload.sla_policy`, the clocks read
 * those company-configured targets and deadlines; otherwise they fall back to
 * LinearBits' standard wall-clock defaults per priority.
 */

const PRIORITIES = ['urgent', 'high', 'normal', 'low'] as const;
export type SupportPriority = (typeof PRIORITIES)[number];

export const PRIORITY_LABEL: Readonly<Record<SupportPriority, string>> = {
  urgent: 'Urgent',
  high: 'High',
  normal: 'Normal',
  low: 'Low',
};

/** Default hours to the first reply and to resolution when no policy is stored. */
export const SLA_TARGETS: Readonly<
  Record<SupportPriority, { readonly respond: number; readonly resolve: number }>
> = {
  urgent: { respond: 1, resolve: 4 },
  high: { respond: 4, resolve: 24 },
  normal: { respond: 24, resolve: 72 },
  low: { respond: 24, resolve: 120 },
};

export interface PolicySlaTargets {
  readonly respond: number;
  readonly resolve: number;
  readonly respondDueAt: number | null;
  readonly resolveDueAt: number | null;
  readonly escalationRole: string | null;
  readonly fromPolicy: boolean;
}

function positiveNumber(value: unknown): number | null {
  if (typeof value === 'number') {
    return Number.isFinite(value) && value > 0 ? value : null;
  }
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value);
    return Number.isFinite(parsed) && parsed > 0 ? parsed : null;
  }
  return null;
}

function storedSlaPolicy(record: ErpRecord): Readonly<Record<string, unknown>> | null {
  const raw = record['raw_payload'];
  if (!raw || typeof raw !== 'object') return null;
  const sla = (raw as Readonly<Record<string, unknown>>)['sla_policy'];
  return sla && typeof sla === 'object' ? (sla as Readonly<Record<string, unknown>>) : null;
}

/** Resolved SLA targets for one ticket or case, preferring `raw_payload.sla_policy`. */
export function slaTargetsFor(record: ErpRecord): PolicySlaTargets {
  const fallback = SLA_TARGETS[priorityOf(record)];
  const sla = storedSlaPolicy(record);
  if (!sla) {
    return {
      respond: fallback.respond,
      resolve: fallback.resolve,
      respondDueAt: null,
      resolveDueAt: null,
      escalationRole: null,
      fromPolicy: false,
    };
  }
  const firstResp = positiveNumber(sla['first_response_hours']);
  const resolution = positiveNumber(sla['resolution_hours']);
  const respondDueAt = time(sla['first_response_due_at']);
  const resolveDueAt = time(sla['resolution_due_at']);
  const roleRaw = String(sla['escalation_role'] ?? '').trim();
  return {
    respond: firstResp ?? fallback.respond,
    resolve: resolution ?? fallback.resolve,
    respondDueAt,
    resolveDueAt,
    escalationRole: roleRaw || null,
    fromPolicy:
      firstResp !== null || resolution !== null || respondDueAt !== null || resolveDueAt !== null,
  };
}

const HOUR_MS = 3_600_000;
/** A clock with less than this share of its target left is due soon. */
const DUE_SOON_SHARE = 0.25;

export function priorityOf(record: ErpRecord): SupportPriority {
  const value = String(record['priority'] ?? '').toLowerCase();
  return (PRIORITIES as readonly string[]).includes(value) ? (value as SupportPriority) : 'normal';
}

function time(value: unknown): number | null {
  const at = Date.parse(String(value ?? ''));
  return Number.isFinite(at) ? at : null;
}

/** When the clock starts: opened, else created. */
function openedAt(record: ErpRecord): number | null {
  return time(record['opened_at']) ?? time(record['created_at']);
}

/** "45 m", "3 h 10 m", "2 d 4 h". */
export function formatDuration(ms: number): string {
  const minutes = Math.max(0, Math.round(Math.abs(ms) / 60_000));
  if (minutes < 60) return `${minutes} m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 48) {
    const rest = minutes % 60;
    return rest ? `${hours} h ${rest} m` : `${hours} h`;
  }
  const days = Math.floor(hours / 24);
  const rest = hours % 24;
  return rest ? `${days} d ${rest} h` : `${days} d`;
}

export type SlaState = 'met' | 'missed' | 'breached' | 'due_soon' | 'on_track' | 'unknown';

export interface SlaClock {
  readonly state: SlaState;
  readonly targetHours: number;
  /** Epoch ms the target falls due; null without an opening time. */
  readonly dueAt: number | null;
  /** "1 h 20 m left", "Breached 2 h ago", "Met in 3 h", "Missed by 1 d". */
  readonly label: string;
  /** Share of the target used, 0–1 (above 1 when breached). */
  readonly used: number;
}

export const SLA_TONE: Readonly<Record<SlaState, 'good' | 'bad' | 'warn' | 'neutral'>> = {
  met: 'good',
  missed: 'bad',
  breached: 'bad',
  due_soon: 'warn',
  on_track: 'neutral',
  unknown: 'neutral',
};

/**
 * One clock: running until `stoppedAt` (the reply or the resolution), then
 * met or missed for good.
 */
export function slaClock(
  start: number | null,
  targetHours: number,
  stoppedAt: number | null,
  now: number,
  policyDueAt: number | null = null,
): SlaClock {
  if (start === null) {
    return { state: 'unknown', targetHours, dueAt: null, label: 'No opening time', used: 0 };
  }
  const dueAt = policyDueAt ?? start + targetHours * HOUR_MS;
  const target = Math.max(1, dueAt - start);
  if (stoppedAt !== null) {
    const took = Math.max(0, stoppedAt - start);
    return took <= target
      ? {
          state: 'met',
          targetHours,
          dueAt,
          label: `Met in ${formatDuration(took)}`,
          used: took / target,
        }
      : {
          state: 'missed',
          targetHours,
          dueAt,
          label: `Missed by ${formatDuration(took - target)}`,
          used: took / target,
        };
  }
  const left = dueAt - now;
  const used = Math.max(0, (now - start) / target);
  if (left < 0)
    return {
      state: 'breached',
      targetHours,
      dueAt,
      label: `Breached ${formatDuration(left)} ago`,
      used,
    };
  return {
    state: left < target * DUE_SOON_SHARE ? 'due_soon' : 'on_track',
    targetHours,
    dueAt,
    label: `${formatDuration(left)} left`,
    used,
  };
}

const DONE = new Set(['resolved', 'closed']);

/** The resolution clock of a ticket or case, stopped by `resolved_at`. */
export function resolutionClock(record: ErpRecord, now: number = Date.now()): SlaClock {
  const status = String(record['status'] ?? '').toLowerCase();
  const resolved = time(record['resolved_at']);
  const stopped = DONE.has(status) ? (resolved ?? time(record['updated_at']) ?? now) : null;
  const targets = slaTargetsFor(record);
  return slaClock(openedAt(record), targets.resolve, stopped, now, targets.resolveDueAt);
}

/**
 * The first-reply clock, stopped by the first reply that is not an internal
 * note. A record resolved without a reply has had its answer.
 */
export function responseClock(
  record: ErpRecord,
  firstReplyAt: number | null,
  now: number = Date.now(),
): SlaClock {
  const status = String(record['status'] ?? '').toLowerCase();
  const stopped =
    firstReplyAt ??
    (DONE.has(status) ? (time(record['resolved_at']) ?? time(record['updated_at']) ?? now) : null);
  const targets = slaTargetsFor(record);
  return slaClock(openedAt(record), targets.respond, stopped, now, targets.respondDueAt);
}

/* ── Queue by priority ─────────────────────────────────────────────────── */

export interface QueueItem {
  readonly record: ErpRecord;
  readonly clock: SlaClock;
}

export interface QueueLane {
  readonly priority: SupportPriority;
  readonly items: readonly QueueItem[];
  readonly breached: number;
  readonly dueSoon: number;
}

const STATE_RANK: Readonly<Record<SlaState, number>> = {
  breached: 0,
  due_soon: 1,
  on_track: 2,
  unknown: 3,
  missed: 4,
  met: 5,
};

/** Queue order: breached first, then due soon, on track and unknown; inside each, soonest due first. */
export function byClock(a: QueueItem, b: QueueItem): number {
  return (
    STATE_RANK[a.clock.state] - STATE_RANK[b.clock.state] ||
    (a.clock.dueAt ?? Infinity) - (b.clock.dueAt ?? Infinity)
  );
}

/**
 * Open and escalated work in priority lanes, urgent first; inside a lane the
 * soonest due (or longest breached) first.
 */
export function priorityQueue(
  records: readonly ErpRecord[],
  now: number = Date.now(),
): QueueLane[] {
  const lanes = new Map<SupportPriority, QueueItem[]>(PRIORITIES.map((p) => [p, []]));
  for (const record of records) {
    const status = String(record['status'] ?? '').toLowerCase();
    if (DONE.has(status)) continue;
    lanes.get(priorityOf(record))!.push({ record, clock: resolutionClock(record, now) });
  }
  return PRIORITIES.map((priority) => {
    const items = lanes.get(priority)!;
    items.sort(byClock);
    return {
      priority,
      items,
      breached: items.filter((i) => i.clock.state === 'breached').length,
      dueSoon: items.filter((i) => i.clock.state === 'due_soon').length,
    };
  });
}

/** Share of resolved records that met their resolution target; null when none are done. */
export function slaMetRate(records: readonly ErpRecord[], now: number = Date.now()): number | null {
  let done = 0;
  let met = 0;
  for (const record of records) {
    const clock = resolutionClock(record, now);
    if (clock.state === 'met' || clock.state === 'missed') {
      done++;
      if (clock.state === 'met') met++;
    }
  }
  return done > 0 ? Math.round((met / done) * 100) : null;
}
