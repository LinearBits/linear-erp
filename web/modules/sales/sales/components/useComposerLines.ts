import { useEffect, useRef, useState } from 'react';
import { announce, useToast } from '@linearbits/sdk/ui';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { unitsIn, useItemUnits } from '@erp/kit/itemUnits';
import { duplicateLine, lineUnits, newLine, type LineDraft } from '../lib/orderComposer';

export type ComposerLinesModel = ReturnType<typeof useComposerLines>;

/**
 * The composer's lines: adding, removing and changing them, moving focus with
 * them, and pricing each as the server would for the customer (price lists,
 * quantity breaks, customer tiers, the variant's own price). A price typed by
 * hand is kept; a newer quote wins over an older. List prices are in the
 * company's currency, so a document in another one keeps the prices typed.
 */
export function useComposerLines({
  lines,
  setLines,
  customerId,
  listPrices,
}: {
  readonly lines: readonly LineDraft[];
  readonly setLines: (next: (prev: readonly LineDraft[]) => readonly LineDraft[]) => void;
  readonly customerId: string;
  readonly listPrices: boolean;
}) {
  const focusLine = useRef<string | null>(null);
  const productInputs = useRef(new Map<string, HTMLInputElement>());
  const quoteSeq = useRef(new Map<string, symbol>());
  const [removed, setRemoved] = useState<{ line: LineDraft; index: number } | null>(null);
  const toast = useToast();
  const units = useItemUnits(lines.map((l) => ({ product: l.productId, variant: l.variantId })));

  useEffect(() => {
    const id = focusLine.current;
    if (!id) return;
    focusLine.current = null;
    productInputs.current.get(id)?.focus();
  }, [lines]);

  const update = (id: string, patch: Partial<LineDraft>) => {
    setLines((prev) => prev.map((l) => (l.id === id ? { ...l, ...patch } : l)));
  };

  const quote = (line: LineDraft, customer: string, prices = listPrices) => {
    if (!line.productId) {
      quoteSeq.current.delete(line.id);
      update(line.id, { pricing: undefined });
      return;
    }
    const seq = Symbol();
    quoteSeq.current.set(line.id, seq);
    update(line.id, {
      pricing: !line.manualPrice ? (prices ? 'pending' : 'unavailable') : undefined,
    });
    let failed = false;
    void Promise.all([
      prices
        ? callErpFunction<Record<string, unknown> | null>('resolvePrice', {
            product_id: line.productId,
            ...(line.variantId ? { variant_id: line.variantId } : {}),
            ...(customer ? { customer_id: customer } : {}),
            quantity: line.quantity > 0 ? lineUnits(line) : 1,
            channel: 'sales_order',
          }).catch(() => {
            failed = true;
            return null;
          })
        : Promise.resolve(null),
      line.productName
        ? Promise.resolve(null)
        : getEntity('Product', line.productId).catch(() => null),
    ]).then(([price, product]) => {
      if (quoteSeq.current.get(line.id) !== seq) return;
      quoteSeq.current.delete(line.id);
      if (failed && !line.manualPrice) {
        const name = line.productName || String(product?.['name'] ?? '') || 'this product';
        toast.push(`Could not read the price of ${name}. Check the price on its line.`, 'error');
      }
      const unit = prices ? Number(price?.['final_price'] ?? product?.['price']) : Number.NaN;
      setLines((prev) =>
        prev.map((l) =>
          l.id !== line.id || l.productId !== line.productId
            ? l
            : {
                ...l,
                pricing:
                  !l.manualPrice && (!prices || failed || !Number.isFinite(unit))
                    ? 'unavailable'
                    : undefined,
                ...(product ? { productName: String(product['name'] ?? '') } : {}),
                ...(!l.manualPrice && Number.isFinite(unit)
                  ? { unitPrice: line.unit ? unitsIn(unit, line.unit.units) : unit }
                  : {}),
              },
        ),
      );
    });
  };

  return {
    lines,
    /** What each product can be entered in. */
    units,
    listPrices,
    removed,
    resetQuotes: () => {
      quoteSeq.current.clear();
      setRemoved(null);
    },
    update,
    change: (line: LineDraft, patch: Partial<LineDraft>) => {
      update(line.id, patch);
      quote({ ...line, ...patch }, customerId);
    },
    /** Quotes every line again, for another customer or lines just put in. */
    requote: (customer: string, of = lines, prices = listPrices) => {
      for (const line of of) quote(line, customer, prices);
    },
    add: () => {
      const line = newLine();
      focusLine.current = line.id;
      setLines((prev) => [...prev, line]);
    },
    addScanned: (productId: string, variantId = '') => {
      const existing = lines.find(
        (l) => l.productId === productId && (l.variantId || '') === variantId && !l.unit,
      );
      if (existing) {
        const nextQty = (Number(existing.quantity) || 0) + 1;
        update(existing.id, { quantity: nextQty });
        quote({ ...existing, quantity: nextQty }, customerId);
        return;
      }
      const blank = lines.find((l) => !l.productId && !l.description.trim());
      if (blank) {
        const patch: Partial<LineDraft> = {
          productId,
          variantId,
          unit: null,
          productName: '',
          manualPrice: false,
          variantPending: false,
          description: '',
          quantity: 1,
        };
        update(blank.id, patch);
        quote({ ...blank, ...patch }, customerId);
        return;
      }
      const line: LineDraft = {
        ...newLine(),
        productId,
        variantId,
        quantity: 1,
      };
      setLines((prev) => [...prev, line]);
      quote(line, customerId);
    },
    duplicate: (index: number) => {
      const source = lines[index];
      if (!source) return;
      const line = duplicateLine(source);
      focusLine.current = line.id;
      setLines((prev) => [...prev.slice(0, index + 1), line, ...prev.slice(index + 1)]);
      if (line.productId && !line.manualPrice) quote(line, customerId);
      announce(`Line ${index + 1} duplicated`);
    },
    remove: (index: number) => {
      const line = lines[index];
      if (!line || lines.length <= 1) return;
      quoteSeq.current.delete(line.id);
      setRemoved({ line, index });
      const next = lines[index + 1] ?? lines[index - 1];
      focusLine.current = next?.id ?? null;
      setLines((prev) => prev.filter((_, i) => i !== index));
      announce(`Line ${index + 1} removed`);
    },
    restore: () => {
      if (!removed) return;
      const { line, index } = removed;
      focusLine.current = line.id;
      setLines((prev) => [...prev.slice(0, index), line, ...prev.slice(index)]);
      setRemoved(null);
      if (line.productId && !line.manualPrice) quote(line, customerId);
      announce(`Line ${index + 1} restored`);
    },
    productInput: (id: string) => (input: HTMLInputElement | null) => {
      if (input) productInputs.current.set(id, input);
      else productInputs.current.delete(id);
    },
  };
}
