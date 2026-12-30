import { useEffect, useRef, useState } from 'react';
import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { packValues, useItemUnits } from '@erp/kit/itemUnits';
import type { PurchaseTemplateLine } from '../lib/purchaseTemplates';
import { validDraftQuantity } from '../lib/lineDraft';
import { listedPriceOf } from '../lib/supplierPrices';
import { useSupplierPrices } from './useSupplierPrices';

export { validDraftQuantity } from '../lib/lineDraft';

const newLine = () => ({
  key: crypto.randomUUID(),
  product: '',
  variant: '',
  quantity: '1',
  /** The pack the quantity counts; '' for the product's own unit. */
  unit: '',
  /** null follows the supplier's price list. */
  typed: null as string | null,
});
type DraftLine = ReturnType<typeof newLine>;

const itemKey = (line: DraftLine) => JSON.stringify([line.product, line.variant]);

/** Whether nobody touched a line since it was added, or put in by a template (`laid`). */
function untouched(line: DraftLine, laid: DraftLine | undefined): boolean {
  const was = laid ?? newLine();
  return (
    line.typed === null &&
    line.product === was.product &&
    (!was.variant || line.variant === was.variant) &&
    line.quantity === was.quantity &&
    line.unit === was.unit
  );
}

/** The lines of an order or RFQ being entered. An order's are priced from its supplier's list. */
export function useDraftLines(
  kind: 'purchase' | 'rfq',
  buyFrom: { readonly supplier: string; readonly currency: string } = {
    supplier: '',
    currency: '',
  },
) {
  const [rows, setLines] = useState(() => [newLine()]);
  const [merge, setMerge] = useState<{ before: DraftLine[]; after: DraftLine[] } | null>(null);
  const units = useItemUnits(kind === 'purchase' ? rows : []);
  const packed = rows.map((row) => ({
    ...row,
    pack: units.unitOf(row.product, row.variant, row.unit),
  }));
  const prices = useSupplierPrices(buyFrom.supplier, buyFrom.currency, packed);
  const lines = packed.map((row, index) => {
    const listed = prices.priceAt(index);
    return {
      ...row,
      listed,
      units: units.unitsOf(row.product, row.variant),
      own: units.ownUnitOf(row.product, row.variant),
      price: row.typed ?? (listed ? String(listedPriceOf(listed, row.pack)) : ''),
    };
  });
  const [removed, setRemoved] = useState<{ line: DraftLine; index: number } | null>(null);
  const autoPicked = useRef(new Set<string>());
  const laid = useRef<ReadonlyMap<string, DraftLine>>(new Map());
  const productIds = [...new Set(lines.map((line) => line.product).filter(Boolean))].sort();
  const variants = useErpResource(
    productIds.length ? `entity:ProductVariant:${kind}:${JSON.stringify(productIds)}` : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('ProductVariant', {
            page,
            size,
            sort: 'name',
            fields: ['id', 'product_id', 'name', 'sku', 'is_active', 'archived'],
            filter: { product_id: { $in: productIds } },
            signal,
          }),
        { maxPages: Infinity },
      ),
  );
  const byProduct = (id: string) =>
    variants.data?.items.filter((v) => v['product_id'] === id) ?? [];

  useEffect(() => {
    const items = variants.data?.items;
    if (!items) return;
    const patches = new Map<string, string>();
    for (const line of rows) {
      if (!line.product || line.variant) continue;
      const token = `${line.key}:${line.product}`;
      if (autoPicked.current.has(token)) continue;
      const active = items.filter(
        (v) => v['product_id'] === line.product && v['is_active'] !== false && !v['archived'],
      );
      if (active.length === 1 && typeof active[0]?.id === 'string') {
        autoPicked.current.add(token);
        patches.set(line.key, active[0].id);
      }
    }
    if (patches.size > 0) {
      setLines((current) =>
        current.map((item) => {
          const picked = patches.get(item.key);
          return picked && !item.variant ? { ...item, variant: picked } : item;
        }),
      );
    }
  }, [rows, variants.data]);

  const complete = (line: (typeof lines)[number]) => {
    if (
      !line.product ||
      (line.unit && !line.pack) ||
      !variants.data ||
      variants.error ||
      !validDraftQuantity(line.quantity)
    )
      return false;
    if (
      kind === 'purchase' &&
      ((line.typed === null && prices.pending) ||
        !line.price.trim() ||
        !Number.isFinite(Number(line.price)) ||
        Number(line.price) < 0)
    )
      return false;
    const options = byProduct(line.product);
    return options.length === 0
      ? !line.variant
      : options.some(
          (option) =>
            option.id === line.variant && option['is_active'] !== false && !option['archived'],
        );
  };
  const ready = lines.filter(complete).length;
  const update = (key: string, patch: Partial<DraftLine>) =>
    setLines((current) => current.map((item) => (item.key === key ? { ...item, ...patch } : item)));
  const add = () => {
    const line = newLine();
    setLines((current) => [...current, line]);
    return line.key;
  };
  const repeated =
    kind === 'rfq' && ready === lines.length && new Set(lines.map(itemKey)).size < lines.length;
  const mergeRepeatedItems = () => {
    if (!repeated) return;
    setRemoved(null);
    const merged = new Map<string, DraftLine>();
    for (const line of rows) {
      const key = itemKey(line);
      const existing = merged.get(key);
      if (!existing) merged.set(key, line);
      else {
        const total = Number(existing.quantity) + Number(line.quantity);
        merged.set(key, { ...existing, quantity: String(Number(total.toFixed(4))) });
      }
    }
    const after = [...merged.values()];
    setMerge({ before: rows, after });
    setLines(after);
  };
  const undoMerge = () => {
    if (merge?.after !== rows) return;
    setLines(merge.before);
    setMerge(null);
  };
  const remove = (index: number) => {
    const line = rows[index];
    if (!line || rows.length < 2) return;
    setRemoved({ line, index });
    setLines((current) => current.filter((item) => item.key !== line.key));
  };
  const restore = () => {
    if (!removed) return;
    setLines((current) => [
      ...current.slice(0, removed.index),
      removed.line,
      ...current.slice(removed.index),
    ]);
    setRemoved(null);
  };
  /** Puts a template's lines in; those of the last one make way unless they were changed. */
  const layLines = (items: readonly PurchaseTemplateLine[]) => {
    const added = items.map((item) => ({
      ...newLine(),
      ...item,
      unit: kind === 'purchase' ? item.unit : '',
    }));
    const before = laid.current;
    laid.current = new Map(added.map((line) => [line.key, line]));
    setRemoved(null);
    setLines((current) => {
      const next = [...current.filter((line) => !untouched(line, before.get(line.key))), ...added];
      return next.length ? next : [newLine()];
    });
  };
  const resetPrices = () => {
    setRemoved(null);
    setLines((current) => current.map((line) => ({ ...line, typed: null })));
  };
  return {
    lines,
    kind,
    ready,
    variants,
    byProduct,
    productIds,
    update,
    add,
    repeated,
    mergeRepeatedItems,
    canUndoMerge: merge?.after === rows,
    undoMerge,
    remove,
    removed,
    restore,
    layLines,
    resetPrices,
    priceError: prices.error,
  };
}

export type DraftLinesState = ReturnType<typeof useDraftLines>;

/** What a line of a purchase order sends for its quantity and price. */
export const orderedValues = (line: DraftLinesState['lines'][number]): Record<string, unknown> => ({
  ...packValues(Number(line.quantity), line.pack),
  [line.pack ? 'pack_price' : 'unit_price']: Number(line.price),
});
