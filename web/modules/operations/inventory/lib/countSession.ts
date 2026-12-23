import type { ItemUnit } from '@erp/kit/itemUnits';
import { num, str } from '@erp/kit/supplyStock';
import { packCountEntry, packCountFields, type PackCount, type PackCounts } from './countPacks';
import { lineKey, parseCounted, type CountLine, type Entries } from './countSheet';

/**
 * A count sheet kept on the server (`getStockCountSheet`) and what this person
 * has typed on it but the server does not have yet. A line is saved with the
 * time its shelf was counted, so a sale in between is not a difference, and
 * with what was last seen on it, so another person's count is not overwritten
 * unseen.
 */

export interface CountedBatch {
  readonly batch_number: string;
  readonly expiry_date?: string | undefined;
  readonly quantity: number;
}

/** A line of `getStockCountSheet` and of the answers of `saveStockCountLines`. */
export interface SheetLineData {
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly expected?: number;
  readonly counted_quantity?: number;
  readonly counted_at?: string;
  readonly counted_by?: string;
  readonly unit_of_measure?: string;
  readonly units_per_pack?: number;
  readonly pack_quantity?: number;
  readonly serial_numbers?: readonly string[];
  readonly batches?: readonly CountedBatch[];
  readonly notes?: string;
  readonly added?: boolean;
  readonly tracks_serials?: boolean;
  readonly tracks_batches?: boolean;
}

export interface StoredCount {
  readonly quantity: number;
  readonly at: string;
  readonly by: string;
  readonly packs: PackCount | undefined;
  readonly serials: readonly string[];
  readonly batches: readonly CountedBatch[];
}

export interface SheetLine extends CountLine {
  /** Added by a counter: the books did not expect it here. */
  readonly added: boolean;
  /** How the item is counted: by naming its serial numbers or its batches, or just how many. */
  readonly tracked: '' | 'serial' | 'batch';
  /** What the server has; null while nobody counted the line. */
  readonly stored: StoredCount | null;
  readonly notes: string;
  /** The server's time when `expected` was read. */
  readonly readAt: string;
}

/** A count that is not on the server yet. */
export interface Draft {
  readonly raw: string;
  readonly packs?: PackCount | undefined;
  readonly serials?: readonly string[] | undefined;
  readonly batches?: readonly CountedBatch[] | undefined;
  /** When the shelf was counted, by the server's clock. */
  readonly at: string;
  /** The `counted_at` seen on the line when it was counted; '' for an uncounted one. */
  readonly seen: string;
  /** `changed`: somebody else counted it meanwhile. `refused`: the server says why in `message`. */
  readonly state: 'waiting' | 'changed' | 'refused';
  readonly message?: string | undefined;
}

export type Drafts = ReadonlyMap<string, Draft>;
export type SheetLines = ReadonlyMap<string, SheetLine>;

function packsOf(data: SheetLineData): PackCount | undefined {
  const count = num(data.pack_quantity);
  const units = num(data.units_per_pack);
  const name = str(data.unit_of_measure);
  if (!(count > 0) || !(units > 0) || !name) return undefined;
  const loose = Math.round((num(data.counted_quantity) - count * units) * 10_000) / 10_000;
  const unit: ItemUnit = { name, units };
  return { unit, packs: String(count), loose: loose > 0 ? String(loose) : '' };
}

export function sheetLine(data: SheetLineData, readAt: string): SheetLine {
  const productId = str(data.product_id);
  const variantId = str(data.product_variant_id);
  return {
    key: lineKey(productId, variantId),
    productId,
    variantId,
    expected: num(data.expected),
    unit: '',
    added: data.added === true,
    tracked: data.tracks_serials ? 'serial' : data.tracks_batches ? 'batch' : '',
    stored:
      data.counted_quantity === undefined
        ? null
        : {
            quantity: num(data.counted_quantity),
            at: str(data.counted_at),
            by: str(data.counted_by),
            packs: packsOf(data),
            serials: data.serial_numbers ?? [],
            batches: data.batches ?? [],
          },
    notes: str(data.notes),
    readAt,
  };
}

/** The counts shown: what this person typed, else what the server has. */
export function shownEntries(lines: SheetLines, drafts: Drafts): Entries {
  const out: Record<string, string> = {};
  for (const line of lines.values()) {
    if (line.stored) out[line.key] = String(line.stored.quantity);
  }
  for (const [key, draft] of drafts) out[key] = draft.raw;
  return out;
}

export function shownPacks(lines: SheetLines, drafts: Drafts): PackCounts {
  const out: Record<string, PackCount> = {};
  for (const line of lines.values()) {
    const packs = drafts.has(line.key) ? drafts.get(line.key)?.packs : line.stored?.packs;
    if (packs) out[line.key] = packs;
  }
  return out;
}

/** Whether a draft can be sent: a waiting one that is a quantity, or empties the line. */
export function isSendable(draft: Draft): boolean {
  return draft.state === 'waiting' && parseCounted(draft.raw) !== null;
}

/** A draft as `saveStockCountLines` takes it; a blank one makes the line uncounted again. */
export function draftEntry(line: SheetLine, draft: Draft): Record<string, unknown> {
  const counted = parseCounted(draft.raw);
  return {
    product_id: line.productId,
    ...(line.variantId ? { product_variant_id: line.variantId } : {}),
    seen_counted_at: draft.seen,
    ...(line.notes ? { notes: line.notes } : {}),
    ...(typeof counted === 'number'
      ? {
          counted_quantity: counted,
          counted_at: draft.at,
          ...packCountFields(draft.packs),
          ...(draft.serials?.length ? { serial_numbers: draft.serials } : {}),
          ...(draft.batches?.length ? { batches: draft.batches } : {}),
        }
      : {}),
  };
}

export interface SavedLine {
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly status: 'saved' | 'changed' | 'refused';
  readonly message?: string;
  readonly line?: SheetLineData | null;
}

/**
 * The sheet after the server answered for the drafts in `sent`. A line typed
 * on again since then keeps its newer count, which now builds on what was saved.
 */
export function settle(
  lines: SheetLines,
  drafts: Drafts,
  sent: Drafts,
  answers: readonly SavedLine[],
  readAt: string,
): { readonly lines: SheetLines; readonly drafts: Drafts } {
  const nextLines = new Map(lines);
  const nextDrafts = new Map(drafts);
  for (const answer of answers) {
    const key = lineKey(answer.product_id, str(answer.product_variant_id));
    const draft = nextDrafts.get(key);
    const newer = draft !== undefined && draft !== sent.get(key);
    if (answer.line) nextLines.set(key, sheetLine(answer.line, readAt));
    else if (answer.status === 'saved' && !newer) nextLines.delete(key);
    if (!draft) continue;
    if (answer.status === 'saved') {
      if (newer) nextDrafts.set(key, { ...draft, seen: str(answer.line?.counted_at) });
      else nextDrafts.delete(key);
    } else {
      nextDrafts.set(key, { ...draft, state: answer.status, message: answer.message });
    }
  }
  return { lines: nextLines, drafts: nextDrafts };
}

/** The sheet with the lines somebody changed; what this person typed stays. */
export function withNews(
  lines: SheetLines,
  news: readonly SheetLineData[],
  readAt: string,
): SheetLines {
  if (news.length === 0) return lines;
  const next = new Map(lines);
  for (const data of news) {
    const line = sheetLine(data, readAt);
    next.set(line.key, line);
  }
  return next;
}

/** Both people's counts of one item together, for a line counted on two shelves. */
export function addedTogether(line: SheetLine, draft: Draft): Omit<Draft, 'at' | 'state'> | null {
  const mine = parseCounted(draft.raw);
  if (!line.stored || typeof mine !== 'number') return null;
  const seen = line.stored.at;
  if (line.tracked === 'serial') {
    const serials = [...new Set([...line.stored.serials, ...(draft.serials ?? [])])];
    return { raw: String(serials.length), serials, seen };
  }
  const sum = (a: number, b: number) => Math.round((a + b) * 10_000) / 10_000;
  if (line.tracked === 'batch') {
    const batches = new Map(line.stored.batches.map((b) => [b.batch_number, b]));
    for (const b of draft.batches ?? []) {
      const have = batches.get(b.batch_number);
      batches.set(b.batch_number, {
        ...have,
        ...b,
        quantity: sum(have?.quantity ?? 0, b.quantity),
      });
    }
    return { raw: String(sum(line.stored.quantity, mine)), batches: [...batches.values()], seen };
  }
  const theirs = line.stored.packs;
  if (theirs && draft.packs?.unit.name === theirs.unit.name) {
    const add = (a: string, b: string) => {
      const total = sum(parseCounted(a) ?? 0, parseCounted(b) ?? 0);
      return total ? String(total) : '';
    };
    const packs: PackCount = {
      unit: theirs.unit,
      packs: add(theirs.packs, draft.packs.packs),
      loose: add(theirs.loose, draft.packs.loose),
    };
    return { raw: packCountEntry(packs), packs, seen };
  }
  return { raw: String(sum(line.stored.quantity, mine)), seen };
}

/** How many counts are typed but not on the server, and how many of those need a decision. */
export function unsavedCount(drafts: Drafts): { readonly unsaved: number; readonly stuck: number } {
  let stuck = 0;
  for (const draft of drafts.values()) if (!isSendable(draft)) stuck += 1;
  return { unsaved: drafts.size, stuck };
}
