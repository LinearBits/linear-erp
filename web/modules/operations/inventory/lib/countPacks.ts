import { unitsIn, type ItemUnit } from '@erp/kit/itemUnits';
import { parseCounted, type Entries } from './countSheet';

/** A line counted in packs, with the pieces found outside them, as typed. */
export interface PackCount {
  readonly unit: ItemUnit;
  readonly packs: string;
  readonly loose: string;
}

export type PackCounts = Readonly<Record<string, PackCount>>;

const NOT_A_QUANTITY = '?';

/** The whole of a pack count as a typed count of the item's own unit: blank while nothing is entered. */
export function packCountEntry(count: PackCount): string {
  const packs = parseCounted(count.packs);
  const loose = parseCounted(count.loose);
  if (packs === null || loose === null) return NOT_A_QUANTITY;
  if (packs === undefined && loose === undefined) return '';
  const total = unitsIn(packs ?? 0, count.unit.units) + (loose ?? 0);
  return String(Math.round(total * 10_000) / 10_000);
}

/** A pack count after a scan of the pack, or of one piece. */
export function scannedInto(count: PackCount, scanned: ItemUnit | null): PackCount {
  const add = (typed: string, by: number) =>
    String(Math.round(((parseCounted(typed) ?? 0) + by) * 10_000) / 10_000);
  if (scanned?.name === count.unit.name) return { ...count, packs: add(count.packs, 1) };
  return { ...count, loose: add(count.loose, scanned?.units ?? 1) };
}

/** What a count line sends about its packs; a line whose packs are blank is only pieces. */
export function packCountFields(count: PackCount | undefined): Record<string, unknown> {
  const packs = count ? parseCounted(count.packs) : undefined;
  if (!count || !packs) return {};
  return {
    unit_of_measure: count.unit.name,
    pack_quantity: packs,
    loose_quantity: parseCounted(count.loose) ?? 0,
  };
}

/** The pack counts that still say what their line's entry does, once blanks were filled. */
export function enteredPackCounts(counts: PackCounts, entries: Entries): PackCounts {
  return Object.fromEntries(
    Object.entries(counts).filter(([key]) => parseCounted(entries[key]) !== undefined),
  );
}
