import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { fetchRegisterStockLevels, type ProductStock } from './posRegisterApi';

/** A count older than this is read again when the cart or the products on screen change. */
const FRESH_MS = 60_000;
/** A page of products and its cart fit one request; more are asked for in several. */
const PRODUCTS_PER_READ = 100;

interface Level {
  readonly stock: ProductStock;
  readonly at: number;
}

const NONE: ReadonlyMap<string, Level> = new Map();
const watchers = new Set<(productIds: readonly string[] | undefined) => void>();

/**
 * Reads the stock the till shows for these products again, after a sale or a
 * return moved it; every product it shows when none are named.
 */
export function refreshRegisterStock(productIds?: readonly string[]): void {
  for (const watcher of watchers) watcher(productIds);
}

/**
 * On-hand counts of the products the till shows (`shown`) and rings up
 * (`inCart`) in its warehouse. A product is asked for once and kept: a shop's
 * whole warehouse is never read. A count that could not be read is unknown,
 * not zero.
 */
export function useRegisterStock(
  warehouseId: string,
  shown: readonly string[],
  inCart: readonly string[],
) {
  const [state, setState] = useState({ warehouseId, levels: NONE });
  const levels = state.warehouseId === warehouseId ? state.levels : NONE;
  const levelsRef = useRef(levels);
  levelsRef.current = levels;
  /** The latest read asked for each product: an earlier one that ends later is dropped. */
  const asked = useRef(new Map<string, AbortController>());

  const read = useCallback(
    async (productIds: readonly string[]) => {
      if (!warehouseId || productIds.length === 0) return;
      const controller = new AbortController();
      for (const id of productIds) asked.current.set(id, controller);
      const found = await fetchRegisterStockLevels(
        warehouseId,
        productIds,
        controller.signal,
      ).catch(() => null);
      const mine = productIds.filter((id) => asked.current.get(id) === controller);
      for (const id of mine) asked.current.delete(id);
      if (controller.signal.aborted || mine.length === 0) return;
      setState((current) => {
        const next = new Map(current.warehouseId === warehouseId ? current.levels : NONE);
        for (const id of mine) {
          const stock = found?.get(id);
          if (stock) next.set(id, { stock, at: Date.now() });
          else next.delete(id);
        }
        return { warehouseId, levels: next };
      });
    },
    [warehouseId],
  );

  useEffect(() => {
    const reads = asked.current;
    return () => {
      for (const controller of reads.values()) controller.abort();
      reads.clear();
    };
  }, [warehouseId]);

  const wanted = useMemo(
    () => [...new Set([...shown, ...inCart])].filter(Boolean),
    [shown, inCart],
  );
  const wantedRef = useRef(wanted);
  wantedRef.current = wanted;
  const shownKey = shown.join(',');
  const cartKey = [...new Set(inCart)].sort().join(',');
  useEffect(() => {
    const oldest = Date.now() - FRESH_MS;
    const due = wantedRef.current.filter(
      (id) => !asked.current.has(id) && !((levelsRef.current.get(id)?.at ?? 0) > oldest),
    );
    for (let i = 0; i < due.length; i += PRODUCTS_PER_READ)
      void read(due.slice(i, i + PRODUCTS_PER_READ));
  }, [read, shownKey, cartKey]);

  useEffect(() => {
    const refresh = (productIds: readonly string[] | undefined) => {
      const known = [...new Set([...levelsRef.current.keys(), ...wantedRef.current])];
      const isBundle = (id: string) => levelsRef.current.get(id)?.stock.bundle === true;
      // A bundle moves its parts, and what is left of a part changes how many
      // bundles there are.
      const due =
        productIds && !productIds.some(isBundle)
          ? known.filter((id) => productIds.includes(id) || isBundle(id))
          : wantedRef.current;
      for (let i = 0; i < due.length; i += PRODUCTS_PER_READ)
        void read(due.slice(i, i + PRODUCTS_PER_READ));
    };
    watchers.add(refresh);
    return () => void watchers.delete(refresh);
  }, [read]);

  return useMemo(() => {
    const byProduct: Record<string, number> = {};
    const byVariant: Record<string, number> = {};
    for (const [id, { stock }] of levels) {
      if (stock.total !== undefined) byProduct[id] = stock.total;
      Object.assign(byVariant, stock.variants);
    }
    /** What is there of a line's product or variant; a size of a bundle with no parts of its own has the bundle's. */
    const stockOf = (line: {
      readonly productId: string;
      readonly variantId?: string | undefined;
    }) =>
      line.variantId
        ? (byVariant[line.variantId] ??
          (levels.get(line.productId)?.stock.bundle ? byProduct[line.productId] : undefined))
        : byProduct[line.productId];
    return { byProduct, byVariant, stockOf };
  }, [levels]);
}
