import type { ErpRecord } from '@erp/kit/entity';
import {
  picksError,
  resolvePicks,
  type LinePicks,
  type ResolvedPicks,
  type TrackingOptions,
} from '@erp/kit/trackingPicks';
import type { CartLine } from './cart';

/**
 * Which units an order's lines take: the serial numbers and batches of goods
 * that track them. The till only proposes; the server checks every one again
 * under a lock when the sale books, so these goods are never sold offline.
 */

export type LineTracks = 'serial' | 'batch';

export const TRACKED_OFFLINE =
  'Goods with serial numbers or batches are sold only with a connection, because the server keeps track of each one. Wait for the connection, or take them off the order.';

/** How a product's units are told apart, as the server decides it: serial numbers before batches. */
export function tracksOf(product: ErpRecord, variant: ErpRecord | null): LineTracks | undefined {
  const on = (key: string) => product[key] === true || variant?.[key] === true;
  if (on('track_serial_numbers')) return 'serial';
  return on('track_batches') ? 'batch' : undefined;
}

/** The picks of two lines that become one. Batches chosen by hand no longer add up, so they go. */
export function joinPicks(
  a: LinePicks | undefined,
  b: LinePicks | undefined,
): LinePicks | undefined {
  const serials = [...new Set([...(a?.serials ?? []), ...(b?.serials ?? [])])];
  return serials.length > 0 ? { serials, batches: null } : undefined;
}

export interface LineUnits {
  /** What the line can take, less what the lines above it took. */
  readonly options: TrackingOptions;
  readonly chosen: ResolvedPicks;
  readonly error: string | null;
}

/**
 * The units of each tracked line, by line key. Two lines of one product never
 * offer the same unit twice. A line is missing while its options are unread.
 */
export function cartUnits(
  lines: readonly CartLine[],
  optionsOf: (line: CartLine) => TrackingOptions | undefined,
): ReadonlyMap<string, LineUnits> {
  const out = new Map<string, LineUnits>();
  const serialsTaken = new Set<string>();
  const batchesTaken = new Map<string, number>();
  for (const line of lines) {
    if (!line.tracks) continue;
    const all = optionsOf(line);
    if (!all) continue;
    const listed = new Set(all.serials);
    const batchKey = (number: string) => `${line.productId}|${number}`;
    const options: TrackingOptions = {
      serials: all.serials?.filter((serial) => !serialsTaken.has(serial)) ?? null,
      serialCount: all.serialCount,
      batches:
        all.serials === null
          ? (all.batches?.flatMap((batch) => {
              const taken = batchesTaken.get(batchKey(batch.batchNumber)) ?? 0;
              const quantity = Math.round((batch.quantity - taken) * 1e4) / 1e4;
              return quantity > 0 ? [{ ...batch, quantity }] : [];
            }) ?? null)
          : null,
    };
    const chosen = resolvePicks(
      options,
      line.picks ?? { serials: null, batches: null },
      line.quantity,
      'earliest',
    );
    // Past the first few hundred only the server knows the rest of the serial numbers.
    const gone =
      all.serials && all.serialCount <= all.serials.length
        ? chosen.serials.find((serial) => !listed.has(serial))
        : undefined;
    const twice = chosen.serials.find((serial) => serialsTaken.has(serial));
    out.set(line.key, {
      options,
      chosen,
      error: gone
        ? `Serial number ${gone} is no longer in stock here.`
        : twice
          ? `Serial number ${twice} is on this order twice.`
          : picksError(options, chosen, line.quantity),
    });
    for (const serial of chosen.serials) serialsTaken.add(serial);
    for (const pick of chosen.batches) {
      const key = batchKey(pick.batch_number);
      batchesTaken.set(key, (batchesTaken.get(key) ?? 0) + pick.quantity);
    }
  }
  return out;
}

/** Marks the lines of these products as tracked: the server knew it when this till did not. */
export function withTracks(
  lines: readonly CartLine[],
  productIds: readonly string[],
  tracks: LineTracks,
): readonly CartLine[] {
  return lines.map((line) => (productIds.includes(line.productId) ? { ...line, tracks } : line));
}

const RAW_SERIALS = 500;

/** The picks of a parked line, as this browser or the server kept them. */
export function parsePicks(raw: unknown): LinePicks | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const row = raw as Record<string, unknown>;
  const serials = Array.isArray(row['serials'])
    ? row['serials']
        .filter((s): s is string => typeof s === 'string' && s.trim() !== '')
        .slice(0, RAW_SERIALS)
    : null;
  const batches =
    row['batches'] && typeof row['batches'] === 'object' && !Array.isArray(row['batches'])
      ? Object.fromEntries(
          Object.entries(row['batches']).filter(
            (entry): entry is [string, string] => typeof entry[1] === 'string',
          ),
        )
      : null;
  return serials || batches ? { serials, batches } : undefined;
}
