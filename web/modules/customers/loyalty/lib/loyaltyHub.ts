import { dayAxisLabel, daysBetween, localDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import type { TrendPoint } from '@erp/kit/trendChart';

/**
 * Loyalty hub figures from the points ledger and the accounts. Ledger points
 * are signed the way the loyalty service books them: EARN adds, REDEEM is
 * negative, VOID and RETURN take back what a sale or return undid (a VOID
 * against a hand-made reference is points taken back by hand), and
 * RETURN_RESTORE gives redeemed points back. A void never changes the entry it
 * undoes; it is its own row that offsets it.
 */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

/** A thrown error's own message, or `fallback` when it has none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

const typeOf = (row: ErpRecord) => String(row['transaction_type'] ?? '').toUpperCase();
const referenceOf = (row: ErpRecord) =>
  String(row['reference_type'] ?? '')
    .trim()
    .toUpperCase();

/** Points taken back by hand (`/loyalty/take-back`): a VOID row against a hand-made reference. */
export function isTakeBack(row: ErpRecord): boolean {
  return typeOf(row) === 'VOID' && referenceOf(row) !== 'SALE';
}

/** The VOID row a voided sale writes to undo its points. */
export function isVoided(row: ErpRecord): boolean {
  return typeOf(row) === 'VOID' && !isTakeBack(row);
}

/** An account still earning and spending (one without a status counts as active). */
export function isActiveAccount(account: ErpRecord): boolean {
  return String(account['status'] ?? 'active').toLowerCase() === 'active';
}

/** The newest `limit` entries, leaving voided sales out unless asked for. */
export function recentEntries(
  rows: readonly ErpRecord[],
  limit: number,
  includeVoided = true,
): readonly ErpRecord[] {
  return (includeVoided ? rows : rows.filter((row) => !isVoided(row))).slice(0, limit);
}

/** Points moved, with their direction: +50, −20. */
export const signedPoints = (value: number): string =>
  `${value > 0 ? '+' : value < 0 ? '−' : ''}${formatCount(Math.abs(value))}`;

/** Where a ledger entry came from (`reference_type`), as words. */
export function ledgerSource(row: ErpRecord): string {
  const source = referenceOf(row).toLowerCase().replace(/_/g, ' ');
  if (source === 'welcome') return 'Welcome points';
  return source ? source.charAt(0).toUpperCase() + source.slice(1) : 'Other';
}

export interface CustomerPoints {
  readonly balance: number;
  readonly earned: number;
  readonly redeemed: number;
  readonly tier: string;
  readonly status: string;
  readonly joinedAt: string;
}

/** The points account the server answered; null when the customer has none. */
export function customerPoints(raw: Record<string, unknown> | null): CustomerPoints | null {
  if (!raw || !Number.isFinite(Number(raw['total_points'] ?? undefined))) return null;
  return {
    balance: num(raw['total_points']),
    earned: num(raw['total_earned']),
    redeemed: num(raw['total_redeemed']),
    tier: String(raw['tier'] ?? ''),
    status: String(raw['status'] ?? '') || 'active',
    joinedAt: String(raw['joined_at'] ?? ''),
  };
}

export interface LedgerSummary {
  readonly awarded: number;
  readonly redeemed: number;
  /** Net of voids, returns, and restores (usually negative). */
  readonly adjusted: number;
  readonly net: number;
  readonly entries: number;
  /** Customers who earned or spent in the window. */
  readonly activeCustomers: number;
}

export function summarizeLedger(rows: readonly ErpRecord[]): LedgerSummary {
  let awarded = 0;
  let redeemed = 0;
  let adjusted = 0;
  const customers = new Set<string>();
  for (const row of rows) {
    const points = num(row['points']);
    const type = typeOf(row);
    if (type === 'EARN') awarded += points;
    else if (type === 'REDEEM') redeemed += Math.abs(points);
    else adjusted += points;
    if (type === 'EARN' || type === 'REDEEM') {
      const customer = String(row['customer_id'] ?? '');
      if (customer) customers.add(customer);
    }
  }
  return {
    awarded,
    redeemed,
    adjusted,
    net: awarded - redeemed + adjusted,
    entries: rows.length,
    activeCustomers: customers.size,
  };
}

/** Points awarded per day from `from` to `to` (both included), zero on quiet days. */
export function awardedPerDay(
  rows: readonly ErpRecord[],
  from: string,
  to: string,
): readonly TrendPoint[] {
  const days = daysBetween(from, to);
  const totals = new Map(days.map((day) => [day, { value: 0, count: 0 }]));
  for (const row of rows) {
    if (typeOf(row) !== 'EARN') continue;
    const day = localDayOf(row['awarded_at']) ?? localDayOf(row['created_at']);
    const bucket = day ? totals.get(day) : undefined;
    if (!bucket) continue;
    bucket.value += num(row['points']);
    bucket.count += 1;
  }
  return days.map((day) => ({
    date: day,
    label: dayAxisLabel(day, days.length),
    value: totals.get(day)?.value ?? 0,
    count: totals.get(day)?.count ?? 0,
  }));
}

/** Accounts by points balance, largest first. */
export function topMembers(accounts: readonly ErpRecord[], limit = 8): readonly ErpRecord[] {
  return [...accounts]
    .filter(isActiveAccount)
    .sort((a, b) => num(b['total_points']) - num(a['total_points']))
    .slice(0, limit);
}

/** How many accounts sit in each tier; accounts without one are "No tier". */
export function tierMix(
  accounts: readonly ErpRecord[],
): readonly { readonly tier: string; readonly count: number }[] {
  const counts = new Map<string, number>();
  for (const account of accounts) {
    const tier = String(account['tier'] ?? '').trim() || 'No tier';
    counts.set(tier, (counts.get(tier) ?? 0) + 1);
  }
  return [...counts.entries()]
    .map(([tier, count]) => ({ tier, count }))
    .sort((a, b) => b.count - a.count || a.tier.localeCompare(b.tier));
}

/** Points still to be spent across active accounts. */
export function outstandingPoints(accounts: readonly ErpRecord[]): number {
  return accounts.filter(isActiveAccount).reduce((sum, a) => sum + num(a['total_points']), 0);
}

/** What one point is worth back, as a percent of spend: 1 pt/unit at 0.01 → 1%. */
export function rewardRate(program: ErpRecord): number {
  return num(program['points_per_unit']) * num(program['redemption_rate']) * 100;
}

/**
 * What a point is worth when redeemed, as the server prices it: the oldest
 * active program with a value above zero (`programs` are active ones, oldest
 * first). Zero means no program gives points a value, so none can be redeemed.
 */
export function pointValueOf(programs: readonly ErpRecord[]): number {
  for (const program of programs) {
    if (String(program['status'] ?? 'active').toLowerCase() !== 'active') continue;
    const rate = num(program['redemption_rate']);
    if (rate > 0) return rate;
  }
  return 0;
}

export const NOT_REDEEMABLE = 'No active program gives points a value, so they can’t be redeemed.';

export interface SourceTotals {
  readonly source: string;
  readonly earned: number;
  readonly spent: number;
}

/** Ledger points per source (`reference_type`: sale, manual adjustment, promotion…), largest movement first. */
export function bySource(rows: readonly ErpRecord[]): readonly SourceTotals[] {
  const out = new Map<string, { earned: number; spent: number }>();
  for (const row of rows) {
    const source =
      String(row['reference_type'] ?? '')
        .trim()
        .toLowerCase() || 'other';
    const entry = out.get(source) ?? { earned: 0, spent: 0 };
    const points = num(row['points']);
    if (points >= 0) entry.earned += points;
    else entry.spent += -points;
    out.set(source, entry);
  }
  return [...out.entries()]
    .map(([source, entry]) => ({ source, ...entry }))
    .sort((a, b) => b.earned + b.spent - (a.earned + a.spent));
}

export interface TierStep {
  readonly id: string;
  readonly name: string;
  readonly required: number;
  readonly discount: number;
}

/** Active membership tiers by the points that reach them, lowest first. */
export function tierLadder(tiers: readonly ErpRecord[]): readonly TierStep[] {
  return tiers
    .filter((t) => String(t['status'] ?? 'active').toLowerCase() !== 'inactive')
    .map((t) => ({
      id: String(t.id ?? ''),
      name: String(t['name'] ?? '').trim() || 'Tier',
      required: num(t['points_required']),
      discount: num(t['discount_percent']),
    }))
    .sort((a, b) => a.required - b.required || a.name.localeCompare(b.name));
}

export interface TierProgress {
  /** The highest tier the lifetime points reach (null below the first). */
  readonly reached: TierStep | null;
  readonly next: TierStep | null;
  /** 0–1 of the way from the reached tier to the next; 1 at the top. */
  readonly progress: number;
  readonly toGo: number;
  /** The account's stored tier is below the one its points reach. */
  readonly promotable: boolean;
}

/**
 * Where an account stands on the ladder by its lifetime points earned (what
 * a tier's `points_required` counts), against the tier it holds now.
 */
export function tierProgress(account: ErpRecord, ladder: readonly TierStep[]): TierProgress {
  const earned = num(account['total_earned']);
  let reached: TierStep | null = null;
  for (const step of ladder) if (earned >= step.required) reached = step;
  const next = ladder.find((step) => step.required > earned) ?? null;
  const floor = reached?.required ?? 0;
  const progress = next
    ? Math.max(0, Math.min(1, (earned - floor) / Math.max(1, next.required - floor)))
    : 1;
  const heldName = String(account['tier'] ?? '')
    .trim()
    .toLowerCase();
  const heldId = String(account['tier_id'] ?? '');
  const held = ladder.find((step) => step.id === heldId || step.name.toLowerCase() === heldName);
  return {
    reached,
    next,
    progress,
    toGo: next ? next.required - earned : 0,
    promotable: reached !== null && (!held || held.required < reached.required),
  };
}

/** The earn multiplier the loyalty service gives a tier by name (its defaults). */
export function tierMultiplier(tier: string): number {
  switch (tier.trim().toLowerCase()) {
    case 'platinum':
      return 3;
    case 'gold':
      return 2;
    case 'silver':
      return 1.5;
    default:
      return 1;
  }
}

/** Reference types the loyalty routes refuse by hand: the server's own postings use them. */
const RESERVED_REFERENCES = new Set(['sale', 'return', 'loyalty_reward', 'welcome']);

export const ADJUST_REASONS = [
  { value: 'goodwill', label: 'Goodwill' },
  { value: 'service_recovery', label: 'Making up for a problem' },
  { value: 'correction', label: 'Correcting a mistake' },
  { value: 'promotion', label: 'Promotion or campaign' },
  { value: 'manual_adjustment', label: 'Other' },
] as const;

/**
 * Give points (`/loyalty/award`) or take them back as a correction
 * (`/loyalty/take-back`, which lowers lifetime earnings too, so the tier
 * follows; a redemption would count as spend instead).
 */
export type AdjustKind = 'award' | 'take-back';

/** The loyalty route each direction posts to. */
export function adjustPath(kind: AdjustKind): string {
  return kind === 'award' ? '/api/v1/loyalty/award' : '/api/v1/loyalty/take-back';
}

/**
 * A fresh key for one adjustment. The server treats a reference it has seen
 * as a retry and does nothing, so each adjustment needs its own, and a retry
 * of the same submit must reuse it.
 */
export function newAdjustKey(): string {
  const raw =
    typeof crypto !== 'undefined' && 'randomUUID' in crypto
      ? crypto.randomUUID()
      : `${Date.now().toString(36)}${Math.random().toString(36).slice(2)}`;
  return raw.replace(/-/g, '').slice(0, 12);
}

/** What the adjust-points sheet holds before it is sent. */
export interface AdjustDraft {
  readonly kind: AdjustKind;
  readonly customerId: string;
  readonly points: string;
  readonly reason: string;
  readonly reference: string;
}

/** A fresh adjustment: give 100 points as goodwill, to `customerId` when one is known. */
export function adjustDraft(customerId = ''): AdjustDraft {
  return { kind: 'award', customerId, points: '100', reason: 'goodwill', reference: '' };
}

/** The draft differs from where it started, so closing would lose something. */
export function draftChanged(draft: AdjustDraft, start: AdjustDraft): boolean {
  return (
    draft.kind !== start.kind ||
    draft.customerId !== start.customerId ||
    draft.points.trim() !== start.points.trim() ||
    draft.reason !== start.reason ||
    draft.reference.trim() !== start.reference.trim()
  );
}

/** The adjust-points field an error belongs to. */
export type AdjustField = 'customer' | 'points' | 'reason';

export type AdjustResult =
  | { readonly ok: true; readonly body: Record<string, unknown> }
  | { readonly ok: false; readonly error: string; readonly field: AdjustField };

/**
 * The `/loyalty/award` or `/loyalty/take-back` body, or why it cannot be sent.
 * `key` names this adjustment (see `newAdjustKey`); the typed reference, when
 * there is one, stays readable in front of it.
 */
export function adjustBody(input: {
  readonly kind: AdjustKind;
  readonly customerId: string;
  readonly points: string;
  readonly reason: string;
  readonly reference: string;
  readonly balance: number | null;
  readonly key: string;
}): AdjustResult {
  if (!input.customerId) return { ok: false, field: 'customer', error: 'Choose the customer.' };
  const points = Number(input.points);
  if (!Number.isInteger(points) || points <= 0) {
    return { ok: false, field: 'points', error: 'Points are a whole number above zero.' };
  }
  if (input.kind === 'take-back' && input.balance !== null && points > input.balance) {
    return {
      ok: false,
      field: 'points',
      error: `They hold only ${countOf(input.balance, 'point')}.`,
    };
  }
  const reason = input.reason.trim().toLowerCase();
  if (!reason) return { ok: false, field: 'reason', error: 'Choose why the points change.' };
  if (RESERVED_REFERENCES.has(reason)) {
    return {
      ok: false,
      field: 'reason',
      error: 'Sale and return points are posted by checkout, not by hand.',
    };
  }
  const reference = input.reference.trim().replace(/\s+/g, '-').slice(0, 60);
  return {
    ok: true,
    body: {
      customer_id: input.customerId,
      points,
      reference_type: reason,
      reference_id: reference ? `${reference}#${input.key}` : `manual-${input.key}`,
    },
  };
}
