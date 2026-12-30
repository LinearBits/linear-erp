import { useCallback, type RefObject } from 'react';
import { formatQuantity } from '@erp/kit/format';
import type { ItemUnit } from '@erp/kit/itemUnits';
import { ErpApiError } from '@erp-platform/api/http';
import { isSendable, type Drafts, type SheetLine, type SheetLines } from '../lib/countSession';
import { packCountEntry, scannedInto, type PackCounts } from '../lib/countPacks';
import { lineKey, parseCounted, type codeIndex, type Entries } from '../lib/countSheet';
import type { LineInfo } from '../lib/countSheetLoad';
import { readCountUnits } from '../lib/countUnits';
import { findByCode } from '../lib/foundItem';
import type { LineEntry } from './useCountSheet';

export interface ScanNote {
  readonly text: string;
  readonly bad: boolean;
}

/** The sheet as it is at the moment a code is scanned. */
interface SheetNow {
  readonly lines: SheetLines;
  readonly drafts: Drafts;
  readonly entries: Entries;
  readonly packCounts: PackCounts;
  readonly info: ReadonlyMap<string, LineInfo>;
  readonly byCode: ReturnType<typeof codeIndex>;
}

/**
 * Counting by scanning: a code adds one of its item, a pack's code the units
 * in the pack, and a serial number that very unit. An item that is not on the
 * sheet is looked up and put on it as found.
 */
export function useCountScan({
  countId,
  now,
  change,
  add,
  onNote,
  onUnits,
  onShow,
}: {
  readonly countId: string;
  readonly now: RefObject<SheetNow>;
  readonly change: (entries: ReadonlyMap<string, LineEntry>) => void;
  readonly add: (line: Pick<SheetLine, 'key' | 'productId' | 'variantId' | 'tracked'>) => void;
  readonly onNote: (note: ScanNote) => void;
  /** Opens the serial numbers or batches of a line. */
  readonly onUnits: (key: string) => void;
  readonly onShow: (key: string) => void;
}) {
  /** Puts an item on the sheet that the books do not expect, and says how it is tracked. */
  const addItem = useCallback(
    async (productId: string, variantId: string): Promise<SheetLine['tracked']> => {
      const key = lineKey(productId, variantId);
      const have = now.current.lines.get(key);
      if (have) return have.tracked;
      const units = await readCountUnits(countId, productId, variantId);
      const tracked = units.tracks_serials ? 'serial' : units.tracks_batches ? 'batch' : '';
      add({ key, productId, variantId, tracked });
      return tracked;
    },
    [add, countId, now],
  );

  const onScan = useCallback(
    async (code: string, locateOnly: boolean) => {
      if (!code) return;
      const count = (
        key: string,
        name: string,
        tracked: SheetLine['tracked'],
        pack: ItemUnit | null,
        serial: string,
      ) => {
        const { drafts, entries, lines, packCounts } = now.current;
        const draft = drafts.get(key);
        if (draft && !isSendable(draft)) {
          onNote({ text: `Resolve the issue on ${name} before scanning it again.`, bad: true });
          return;
        }
        if (tracked === 'serial' && serial) {
          const have = drafts.get(key)?.serials ?? lines.get(key)?.stored?.serials ?? [];
          const twice = have.includes(serial);
          if (!twice) {
            const serials = [...have, serial];
            change(new Map([[key, { raw: String(serials.length), serials }]]));
          }
          onNote({
            text: twice ? `${serial} is already counted.` : `${name}: ${serial}`,
            bad: false,
          });
          return;
        }
        if (tracked) {
          onUnits(key);
          return;
        }
        const counted = packCounts[key];
        if (counted) {
          const packs = scannedInto(counted, pack);
          const raw = packCountEntry(packs);
          change(new Map([[key, { raw, packs }]]));
          onNote({ text: `${name}: ${formatQuantity(Number(raw))}`, bad: false });
          return;
        }
        const typed = parseCounted(entries[key]);
        const next = Math.round(((typed ?? 0) + (pack?.units ?? 1)) * 10_000) / 10_000;
        change(new Map([[key, { raw: String(next) }]]));
        onNote({ text: `${name}: ${formatQuantity(next)}`, bad: false });
      };

      const known = now.current.byCode.get(code.toLowerCase());
      if (known === null) {
        onNote({
          text: 'Several items or packs share this code. Find the line by name or SKU.',
          bad: true,
        });
        return;
      }
      if (known) {
        const item = now.current.info.get(known.key);
        const name = `${item?.name ?? 'Item'}${item?.variant ? ` · ${item.variant}` : ''}`;
        if (locateOnly) onNote({ text: `Located ${name}. Count unchanged.`, bad: false });
        else
          count(known.key, name, now.current.lines.get(known.key)?.tracked ?? '', known.pack, '');
        onShow(known.key);
        return;
      }
      if (locateOnly) {
        onNote({ text: 'No line on this sheet has that code.', bad: true });
        return;
      }
      try {
        const found = await findByCode(code);
        if (!found) {
          onNote({ text: `No item has the code ${code}.`, bad: true });
          return;
        }
        const key = lineKey(found.productId, found.variantId);
        const listed = now.current.lines.has(key);
        const tracked = await addItem(found.productId, found.variantId);
        const name = now.current.info.get(key)?.name;
        count(
          key,
          listed ? (name ?? code) : `${code} was not on the sheet. Added as found`,
          tracked,
          found.pack,
          found.serial,
        );
        onShow(key);
      } catch (err) {
        onNote({
          text: `${code} could not be looked up${err instanceof ErpApiError ? `: ${err.message}` : '. Check the connection and scan it again.'}`,
          bad: true,
        });
      }
    },
    [addItem, change, now, onNote, onShow, onUnits],
  );

  return { addItem, onScan };
}
