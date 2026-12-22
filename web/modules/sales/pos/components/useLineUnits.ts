import { useMemo } from 'react';
import { linePicksText, picksPayload } from '@erp/kit/trackingPicks';
import { sellableLineKey, useSellableTracking } from '@erp/components/SellableTracking';
import type { CartLine } from '../lib/cart';
import { cartUnits, TRACKED_OFFLINE, type LineUnits } from '../lib/lineTracking';

/**
 * The serial numbers and batches the order's lines take from this till's
 * warehouse. Batches fill themselves, earliest expiry first; a serial number
 * is always chosen. Payment waits until every tracked line has its units.
 */
export function useLineUnits({
  lines,
  warehouseId,
  online,
}: {
  readonly lines: readonly CartLine[];
  readonly warehouseId: string;
  readonly online: boolean;
}) {
  const sellable = useSellableTracking(
    online
      ? lines
          .filter((line) => line.tracks)
          .map((line) => ({
            productId: line.productId,
            variantId: line.variantId ?? '',
            warehouseId,
          }))
      : [],
  );
  const options = sellable.data;
  const units = useMemo(
    () =>
      cartUnits(lines, (line) =>
        options?.get(
          sellableLineKey({
            productId: line.productId,
            variantId: line.variantId ?? '',
            warehouseId,
          }),
        ),
      ),
    [lines, options, warehouseId],
  );
  const problemOf = (line: CartLine): string | null => {
    if (!line.tracks) return null;
    if (!online) return 'Needs a connection';
    const found = units.get(line.key);
    if (found) return found.error;
    return line.tracks === 'serial'
      ? 'Serial numbers are not loaded yet'
      : 'Batches are not loaded yet';
  };
  /** The line's units as checkout sends them. */
  const payloadOf = (line: CartLine): Readonly<Record<string, unknown>> => {
    const found = units.get(line.key);
    return found ? picksPayload(found.chosen) : {};
  };
  return {
    unitsOf: (key: string): LineUnits | undefined => units.get(key),
    problemOf,
    /** The first line whose units are still to be chosen. */
    unsettled: () => lines.find((line) => problemOf(line) !== null) ?? null,
    /** Why the order cannot be sold now, whatever is chosen. */
    blocked: !online && lines.some((line) => line.tracks) ? TRACKED_OFFLINE : null,
    payloadOf,
    /** "Serial SN-1, SN-2", as the order shows them. */
    textOf: (line: CartLine) => linePicksText(payloadOf(line)),
    warehouseId,
    loading: sellable.loading,
    error: sellable.error,
    reload: sellable.reload,
  };
}
