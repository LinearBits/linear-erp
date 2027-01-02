import { formatDate, formatQuantity } from './format';

/**
 * The serial numbers and batches a document line names: what can be chosen,
 * what is chosen when nothing was picked by hand, and what is wrong with it.
 * The server checks the same before it moves stock.
 */

const EPSILON = 0.00005;

export interface BatchOption {
  readonly batchNumber: string;
  /** YYYY-MM-DD, empty when it does not expire. */
  readonly expiryDate: string;
  readonly quantity: number;
}

export interface TrackingOptions {
  /** Null when the line's product does not track serial numbers. */
  readonly serials: readonly string[] | null;
  /** How many serial numbers there are when `serials` lists only the first. */
  readonly serialCount: number;
  /** Null when the line's product does not track batches. */
  readonly batches: readonly BatchOption[] | null;
}

/** What was picked by hand; null leaves it to `defaultPicks`. */
export interface LinePicks {
  readonly serials: readonly string[] | null;
  readonly batches: Readonly<Record<string, string>> | null;
}

export const NO_PICKS: LinePicks = { serials: null, batches: null };

export interface BatchPick {
  readonly batch_number: string;
  readonly quantity: number;
}

export interface ResolvedPicks {
  readonly serials: readonly string[];
  readonly batches: readonly BatchPick[];
}

/**
 * Which units a line takes when none were picked: `earliest` fills it from
 * the batches in their order, earliest expiry first (goods going out);
 * `certain` only when there is no choice to make (goods coming back).
 */
export type PickDefault = 'earliest' | 'certain';

const round = (value: number) => Math.round(value * 1e4) / 1e4;

function fillBatches(batches: readonly BatchOption[], quantity: number): readonly BatchPick[] {
  const picks: BatchPick[] = [];
  let left = quantity;
  for (const batch of batches) {
    if (left <= 0) break;
    const take = round(Math.min(left, batch.quantity));
    if (take <= 0) continue;
    picks.push({ batch_number: batch.batchNumber, quantity: take });
    left = round(left - take);
  }
  return picks;
}

function resolveBatches(
  batches: readonly BatchOption[] | null,
  selected: LinePicks['batches'],
  quantity: number,
  byDefault: PickDefault,
): readonly BatchPick[] {
  if (!batches || !(quantity > 0)) return [];
  if (!selected) {
    if (byDefault === 'certain' && batches.length !== 1) {
      const total = batches.reduce((sum, batch) => sum + batch.quantity, 0);
      if (Math.abs(total - quantity) >= EPSILON) return [];
    }
    return fillBatches(batches, quantity);
  }
  const picks: BatchPick[] = [];
  for (const { batchNumber } of batches) {
    if (!Object.hasOwn(selected, batchNumber)) continue;
    const amount = Number(selected[batchNumber] ?? 0);
    if (amount !== 0) picks.push({ batch_number: batchNumber, quantity: amount });
  }
  return picks;
}

export function resolvePicks(
  options: TrackingOptions,
  picks: LinePicks,
  quantity: number,
  byDefault: PickDefault,
): ResolvedPicks {
  const serials = options.serials;
  const allRequired =
    byDefault === 'certain' && serials?.length === quantity && options.serialCount === quantity;
  return {
    serials: serials === null ? [] : (picks.serials ?? (allRequired ? serials : [])),
    batches: resolveBatches(options.batches, picks.batches, quantity, byDefault),
  };
}

/** What stops the line from taking these units, or null. */
export function picksError(
  options: TrackingOptions,
  chosen: ResolvedPicks,
  quantity: number,
): string | null {
  if (!(quantity > 0)) return null;
  if (options.serials) {
    if (!Number.isInteger(quantity)) return 'Goods with serial numbers go in whole units.';
    if (chosen.serials.length !== quantity)
      return `Choose ${formatQuantity(quantity)} serial number${quantity === 1 ? '' : 's'}; ${chosen.serials.length} chosen.`;
  }
  if (options.batches) {
    const available = new Map<string, number>();
    for (const batch of options.batches) {
      if (!available.has(batch.batchNumber)) available.set(batch.batchNumber, batch.quantity);
    }
    let sum = 0;
    for (const pick of chosen.batches) {
      const most = available.get(pick.batch_number) ?? 0;
      if (!Number.isFinite(pick.quantity) || pick.quantity < 0)
        return `Enter a quantity of 0 or more for batch ${pick.batch_number}.`;
      if (pick.quantity > most + EPSILON)
        return `Only ${formatQuantity(most)} of batch ${pick.batch_number} can be taken.`;
      sum += pick.quantity;
    }
    if (Math.abs(sum - quantity) > EPSILON)
      return `The batches must add up to ${formatQuantity(quantity)}; they add up to ${formatQuantity(round(sum))}.`;
  }
  return null;
}

/** The picks as a document line carries them. */
export function picksPayload(chosen: ResolvedPicks): Record<string, unknown> {
  return {
    ...(chosen.serials.length ? { serial_numbers: chosen.serials } : {}),
    ...(chosen.batches.length ? { batches: chosen.batches } : {}),
  };
}

/** "Batch A1, expires 12 Jan 2027". */
export function batchLabel(batch: BatchOption): string {
  const expires = formatDate(batch.expiryDate);
  return `Batch ${batch.batchNumber}${batch.expiryDate && expires ? `, expires ${expires}` : ''}`;
}

/** The units a stored document line names, for reading: "Serial SN-1, SN-2". */
export function linePicksText(item: Readonly<Record<string, unknown>>): string {
  const serials = Array.isArray(item['serial_numbers'])
    ? item['serial_numbers'].filter((s): s is string => typeof s === 'string' && s !== '')
    : [];
  const batches = (Array.isArray(item['batches']) ? item['batches'] : []).flatMap((raw) => {
    const batch = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>;
    const number = typeof batch['batch_number'] === 'string' ? batch['batch_number'] : '';
    return number ? [`${number} × ${formatQuantity(Number(batch['quantity']) || 0)}`] : [];
  });
  return [
    serials.length ? `Serial ${serials.join(', ')}` : '',
    batches.length ? `Batch ${batches.join(', ')}` : '',
  ]
    .filter(Boolean)
    .join(' · ');
}
