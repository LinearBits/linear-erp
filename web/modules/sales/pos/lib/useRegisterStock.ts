import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { fetchRegisterStockLevels, type ProductStock } from './posRegisterApi';

/** A count older than this is read again when the cart or the products on screen change. */
const FRESH_MS = 60_000;
/** A page of products and its cart fit one request; more are asked for in several. */
const PRODUCTS_PER_READ = 100;
const REFRESH_STOCK_EVENT = 'erp:pos-refresh-register-stock';

interface Level {
  readonly stock: ProductStock;
  readonly at: number;
}

/**
 * Reads the stock the till shows for these products again, after a sale or a
 * return moved it; every product it shows when none are named.
 */
export function refreshRegisterStock(productIds?: readonly string[]): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(
    new CustomEvent<readonly string[] | undefined>(REFRESH_STOCK_EVENT, { detail: productIds }),
  );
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
  ready = true,
) {
  const scopeKey = warehouseId || '__company__';
  const emptyLevels = useMemo<ReadonlyMap<string, Level>>(() => new Map(), []);
  const [state, setState] = useState<{
    readonly scopeKey: string;
    readonly levels: ReadonlyMap<string, Level>;
  }>(() => ({ scopeKey, levels: emptyLevels }));
  const levels = state.scopeKey === scopeKey ? state.levels : emptyLevels;
  const levelsRef = useRef(levels);
  levelsRef.current = levels;
  /** The latest read asked for each product: an earlier one that ends later is dropped. */
  const asked = useRef(new Map<string, AbortController>());

  const read = useCallback(
    async (productIds: readonly string[]) => {
      if (!ready || productIds.length === 0) return;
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
        const next = new Map(current.scopeKey === scopeKey ? current.levels : undefined);
        for (const id of mine) {
          const stock = found?.get(id);
          if (stock) next.set(id, { stock, at: Date.now() });
          else next.delete(id);
        }
        return { scopeKey, levels: next };
      });
    },
    [warehouseId, scopeKey, ready],
  );

  useEffect(() => {
    const reads = asked.current;
    return () => {
      for (const controller of reads.values()) controller.abort();
      reads.clear();
    };
  }, [scopeKey]);

  const wanted = useMemo(
    () => [...new Set([...shown, ...inCart])].filter(Boolean),
    [shown, inCart],
  );
  const wantedRef = useRef(wanted);
  wantedRef.current = wanted;
  const shownKey = shown.join(',');
  const cartKey = [...new Set(inCart)].sort().join(',');
  useEffect(() => {
    if (!ready) return;
    const oldest = Date.now() - FRESH_MS;
    const due = wantedRef.current.filter(
      (id) => !asked.current.has(id) && !((levelsRef.current.get(id)?.at ?? 0) > oldest),
    );
    for (let i = 0; i < due.length; i += PRODUCTS_PER_READ)
      void read(due.slice(i, i + PRODUCTS_PER_READ));
  }, [read, ready, shownKey, cartKey]);

  useEffect(() => {
    const onRefresh = (event: Event) => {
      const productIds = (event as CustomEvent<readonly string[] | undefined>).detail;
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
    window.addEventListener(REFRESH_STOCK_EVENT, onRefresh);
    return () => window.removeEventListener(REFRESH_STOCK_EVENT, onRefresh);
  }, [read]);

  return useMemo(() => {
    const byProduct: Record<string, number> = {};
    const byVariant: Record<string, number> = {};
    const checkedIds = new Set<string>();
    for (const [id, { stock }] of levels) {
      checkedIds.add(id);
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
    return { byProduct, byVariant, stockOf, checkedIds };
  }, [levels]);
}
