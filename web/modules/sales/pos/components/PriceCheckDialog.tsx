import { useEffect, useState, type FormEvent } from 'react';
import { MapPinIcon, PlusIcon, ScanSearchIcon, SearchIcon, WarehouseIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Skeleton, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { Barcode } from '@erp/components/Barcode';
import { BarcodeScanButton } from '@erp/components/BarcodeScanDialog';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { errorText } from '../lib/errors';
import { lookupCode } from '../lib/posApi';
import { loadPosProducts } from '../lib/posCatalogReads';
import { scanMatchOf } from '../lib/scanner';
import type { PickedItem } from './ProductSearch';

interface InspectedItem {
  readonly product: ErpRecord;
  readonly variant: ErpRecord | null;
}

/**
 * Price Check & Multi-Warehouse Stock Inspector (`F3`): scan any barcode or
 * search catalog items without touching the active cart; inspect exact price,
 * SKU, and live available stock across every warehouse, with 1-click Add to cart.
 */
export function PriceCheckDialog({
  open,
  currency,
  currentWarehouseId,
  onAddToCart,
  onClose,
}: {
  readonly open: boolean;
  readonly currency: string;
  readonly currentWarehouseId: string;
  readonly onAddToCart: (item: PickedItem) => void;
  readonly onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const [debounced, setDebounced] = useState('');
  const [selected, setSelected] = useState<InspectedItem | null>(null);
  const [lookingUp, setLookingUp] = useState(false);
  const [lookupError, setLookupError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setQuery('');
    setDebounced('');
    setSelected(null);
    setLookupError(null);
  }, [open]);

  useEffect(() => {
    const trimmed = query.trim();
    if (trimmed.length < 2) {
      setDebounced('');
      return;
    }
    const timer = window.setTimeout(() => setDebounced(trimmed), 180);
    return () => window.clearTimeout(timer);
  }, [query]);

  const searchResults = useErpResource(
    open && debounced.length >= 2 && !selected ? `pos:price-check-search:${debounced}` : null,
    (signal) =>
      loadPosProducts({
        query: debounced,
        category: '',
        often: false,
        oftenSold: [],
        page: 0,
        pageSize: 8,
        signal,
      }),
  );

  const selectedProductId = String(selected?.product.id ?? '');
  const selectedVariantId = String(selected?.variant?.id ?? '');

  const stockLevels = useErpResource(
    open && selectedProductId
      ? `pos:price-check-stock:${selectedProductId}:${selectedVariantId}`
      : null,
    async (signal) => {
      const [levels, warehouses] = await Promise.all([
        listEntities('StockLevel', {
          filter: {
            product_id: selectedProductId,
            ...(selectedVariantId ? { variant_id: selectedVariantId } : {}),
          },
          size: 50,
          fields: ['id', 'warehouse_id', 'quantity', 'available_quantity', 'reserved_quantity'],
          signal,
        }),
        listEntities('Warehouse', {
          filter: { is_active: true },
          size: 50,
          fields: ['id', 'name', 'code'],
          signal,
        }),
      ]);
      const nameById = new Map<string, string>();
      for (const w of warehouses.items) {
        if (typeof w.id === 'string') {
          nameById.set(w.id, String(w['name'] ?? w['code'] ?? w.id));
        }
      }
      const rows = levels.items.map((row) => {
        const wid = String(row['warehouse_id'] ?? '');
        const avail = Number(row['available_quantity'] ?? row['quantity'] ?? 0);
        const reserved = Number(row['reserved_quantity'] ?? 0);
        return {
          warehouseId: wid,
          warehouseName: nameById.get(wid) ?? (wid || 'Warehouse'),
          available: Number.isFinite(avail) ? avail : 0,
          reserved: Number.isFinite(reserved) ? reserved : 0,
          isCurrent: wid !== '' && wid === currentWarehouseId,
        };
      });
      return rows.toSorted((a, b) => Number(b.isCurrent) - Number(a.isCurrent));
    },
  );

  const runScanCode = async (rawCode: string) => {
    const code = rawCode.trim();
    if (!code) return;
    setQuery(code);
    setLookingUp(true);
    setLookupError(null);
    try {
      const res = await lookupCode(code);
      const match = scanMatchOf(res, code);
      if (match.kind === 'product') {
        const [product, variant] = await Promise.all([
          getEntity('Product', match.productId),
          match.variantId ? getEntity('ProductVariant', match.variantId) : Promise.resolve(null),
        ]);
        if (product) {
          setSelected({ product, variant });
          return;
        }
      }
      const first = searchResults.data?.items[0];
      if (first) {
        setSelected({ product: first, variant: null });
      } else {
        setLookupError(`No item found matching “${code}”.`);
      }
    } catch (err) {
      setLookupError(errorText(err, `Could not look up “${code}”.`));
    } finally {
      setLookingUp(false);
    }
  };

  const runScanLookup = async (e: FormEvent) => {
    e.preventDefault();
    await runScanCode(query);
  };

  const priceOf = (item: InspectedItem): number | null => {
    const raw = item.variant?.['price'] ?? item.product['price'];
    const n = Number(raw);
    return raw !== null && raw !== undefined && raw !== '' && Number.isFinite(n) ? n : null;
  };

  const itemPrice = selected ? priceOf(selected) : null;
  const totalAcrossWarehouses = (stockLevels.data ?? []).reduce((s, r) => s + r.available, 0);

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      hue="emerald"
      title="Price check & stock inspector"
      subtitle="Scan a barcode or search without changing the cart"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <ScanSearchIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        <>
          <ErpDialogCancel>Close</ErpDialogCancel>
          {selected && (
            <>
              <Btn
                size="sm"
                variant="ghost"
                onClick={() => {
                  setSelected(null);
                  setQuery('');
                }}
              >
                Scan next
              </Btn>
              <Btn
                size="sm"
                variant="primary"
                icon={<PlusIcon className="size-3.5" />}
                onClick={() => {
                  onAddToCart({ product: selected.product, variant: selected.variant });
                  onClose();
                }}
              >
                Add to cart
              </Btn>
            </>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <form onSubmit={(e) => void runScanLookup(e)} className="flex items-center gap-2">
          <div className="relative flex-1">
            <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-ink3" />
            <TextInput
              autoFocus
              autoComplete="off"
              placeholder="Scan barcode, SKU, or type product name…"
              aria-label="Barcode, SKU, or product name"
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setSelected(null);
                setLookupError(null);
              }}
              className="ps-8"
            />
          </div>
          <Btn size="sm" variant="ghost" type="submit" loading={lookingUp}>
            Check
          </Btn>
          <BarcodeScanButton
            size="sm"
            label="Scan"
            title="Scan product barcode for price check"
            onScanned={(code) => void runScanCode(code)}
          />
        </form>

        {lookupError && (
          <p role="alert" className={cn(chromeText.xs, 'm-0 text-bad')}>
            {lookupError}
          </p>
        )}

        {selected ? (
          <div className="flex flex-col gap-3">
            <div className="flex items-start justify-between gap-3 rounded-[var(--radius)] border border-[var(--eh-line)] bg-[var(--eh-soft)]/50 p-3">
              <div className="min-w-0">
                <p className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
                  <bdi dir="auto">
                    {String(selected.product['name'] ?? 'Product')}
                    {selected.variant ? ` · ${String(selected.variant['name'] ?? '')}` : ''}
                  </bdi>
                </p>
                <p className={cn(chromeText.xs, 'm-0 mt-0.5 font-mono text-ink3')}>
                  {[
                    selected.variant?.['sku'] ?? selected.product['sku'],
                    selected.variant?.['barcode'] ?? selected.product['barcode'],
                  ]
                    .filter((v): v is string => typeof v === 'string' && v !== '')
                    .join(' · ') || 'No SKU / barcode'}
                </p>
              </div>
              <div className="shrink-0 text-end">
                <p className="pos-money--price erp-num m-0 text-xl font-bold">
                  {itemPrice !== null ? formatMoney(itemPrice, currency || undefined) : '—'}
                </p>
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  {selected.product['tax_rate'] !== undefined &&
                  selected.product['tax_rate'] !== null
                    ? `Tax ${Number(selected.product['tax_rate'])}%`
                    : 'Standard tax'}
                </p>
              </div>
            </div>

            {(() => {
              const codeVal = String(
                selected.variant?.['barcode'] ??
                  selected.product['barcode'] ??
                  selected.variant?.['sku'] ??
                  selected.product['sku'] ??
                  '',
              ).trim();
              return codeVal ? (
                <div className="flex justify-center">
                  <Barcode value={codeVal} showText height={38} className="h-9 max-w-56" />
                </div>
              ) : null;
            })()}

            <div className="flex flex-col gap-1.5">
              <div className="flex items-center justify-between gap-2">
                <span
                  className={cn(
                    chromeText.xs,
                    'inline-flex items-center gap-1.5 font-semibold text-ink',
                  )}
                >
                  <WarehouseIcon className="size-3.5 text-ink3" aria-hidden="true" />
                  Stock across locations
                </span>
                <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
                  Total {formatCount(totalAcrossWarehouses)} available
                </span>
              </div>
              {stockLevels.loading ? (
                <Skeleton className="h-20 w-full" ariaLabel="Loading stock levels" />
              ) : (stockLevels.data ?? []).length === 0 ? (
                <p
                  className={cn(
                    chromeText.xs,
                    'm-0 rounded-[var(--radius)] border border-edge bg-panel2/40 px-3 py-2.5 text-ink3',
                  )}
                >
                  No warehouse stock records found for this item.
                </p>
              ) : (
                <ul className="m-0 flex list-none flex-col gap-1 p-0">
                  {(stockLevels.data ?? []).map((row) => (
                    <li
                      key={row.warehouseId || row.warehouseName}
                      className={cn(
                        'flex items-center justify-between gap-2 rounded-[var(--radius)] border px-3 py-2',
                        row.isCurrent
                          ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]/50'
                          : 'border-edge bg-panel',
                      )}
                    >
                      <span
                        className={cn(
                          chromeText.xs,
                          'inline-flex items-center gap-1.5 font-medium text-ink',
                        )}
                      >
                        {row.isCurrent && (
                          <MapPinIcon className="size-3 text-[var(--eh-ink)]" aria-hidden="true" />
                        )}
                        {row.warehouseName}
                        {row.isCurrent && (
                          <span className="rounded bg-[var(--eh-soft-2)] px-1.5 py-0.5 text-[var(--eh-ink)]">
                            This store
                          </span>
                        )}
                      </span>
                      <span
                        className={cn(
                          chromeText.xs,
                          'font-semibold tabular-nums',
                          row.available <= 0
                            ? 'text-bad'
                            : row.available <= 5
                              ? 'text-warn'
                              : 'text-good',
                        )}
                      >
                        {formatCount(row.available)} avail
                        {row.reserved > 0 ? ` · ${formatCount(row.reserved)} rsv` : ''}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        ) : debounced.length >= 2 ? (
          <div className="flex flex-col gap-1">
            {searchResults.loading ? (
              <Skeleton className="h-28 w-full" ariaLabel="Searching products" />
            ) : (searchResults.data?.items ?? []).length === 0 ? (
              <p className={cn(chromeText.xs, 'm-0 py-4 text-center text-ink3')}>
                No products match “{debounced}”.
              </p>
            ) : (
              <ul className="pos-scroll m-0 flex max-h-60 list-none flex-col gap-1 overflow-y-auto p-0">
                {(searchResults.data?.items ?? []).map((product) => {
                  const pNum = Number(product['price']);
                  return (
                    <li key={String(product.id)}>
                      <button
                        tabIndex={0}
                        type="button"
                        onClick={() => setSelected({ product, variant: null })}
                        className={cn(
                          focusRing,
                          'flex w-full items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2 text-start hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]/40',
                        )}
                      >
                        <div className="min-w-0">
                          <p className={cn(chromeText.xs, 'm-0 truncate font-medium text-ink')}>
                            {String(product['name'] ?? product['sku'] ?? 'Product')}
                          </p>
                          <p className={cn(chromeText.xs, 'm-0 truncate font-mono text-ink3')}>
                            {String(product['sku'] ?? product['barcode'] ?? '')}
                          </p>
                        </div>
                        <span
                          className={cn(
                            chromeText.xs,
                            'shrink-0 font-semibold tabular-nums text-ink',
                          )}
                        >
                          {Number.isFinite(pNum) ? formatMoney(pNum, currency || undefined) : '—'}
                        </span>
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>
        ) : (
          <p
            className={cn(
              chromeText.xs,
              'm-0 rounded-[var(--radius)] border border-dashed border-edge bg-panel2/30 px-3 py-5 text-center text-ink3',
            )}
          >
            Scan any item barcode or type 2+ characters to inspect live pricing and multi-warehouse
            availability.
          </p>
        )}
      </div>
    </ErpDialog>
  );
}
