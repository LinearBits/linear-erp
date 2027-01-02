import { useEffect, useMemo, useRef, useState } from 'react';
import { CheckIcon, LayersIcon, MinusIcon, PlusIcon, SearchIcon, SparklesIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, TextInput } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney, formatQuantity } from '@erp/kit/format';
import { monogram } from '@erp/kit/supplyStock';
import { hueForName } from '@linearbits/sdk';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { measuredUnit } from '../lib/measured';
import { buildVariantMatrix, variantDeltaText } from '../lib/variantAxes';

export type VariantStockLookup = ReadonlyMap<string, number> | Readonly<Record<string, number>>;

function readStock(source: VariantStockLookup | undefined, id: string): number | undefined {
  if (!source || !id) return undefined;
  if (typeof (source as ReadonlyMap<string, number>).get === 'function') {
    return (source as ReadonlyMap<string, number>).get(id);
  }
  const value = (source as Readonly<Record<string, number>>)[id];
  return typeof value === 'number' ? value : undefined;
}

function numericPrice(row: ErpRecord | null | undefined): number | null {
  if (!row) return null;
  const raw = row['price'];
  if (raw == null || String(raw).trim() === '') return null;
  const n = Number(raw);
  return Number.isFinite(n) ? n : null;
}

/**
 * Centered Smart Variant Matrix Dialog.
 * Auto-detects option axes (e.g. Color × Size) into interactive filter pills,
 * shows live per-variant stock, SKU, price delta, quantity stepper, 1–9 quick
 * keys, and supports both "Add & Close" and "Add & Keep Picking" multi-add —
 * plus in-place variant swapping when launched from a cart line.
 */
export function VariantPickerDialog({
  open,
  product,
  variants,
  currency,
  stockByVariant,
  mode = 'add',
  currentVariantId,
  onPick,
  onClose,
}: {
  readonly open: boolean;
  readonly product: ErpRecord;
  readonly variants: readonly ErpRecord[];
  readonly currency: string | undefined;
  readonly stockByVariant?: VariantStockLookup | undefined;
  readonly mode?: 'add' | 'swap' | undefined;
  readonly currentVariantId?: string | undefined;
  readonly onPick: (variant: ErpRecord, quantity: number, keepOpen: boolean) => void;
  readonly onClose: () => void;
}) {
  const productLabel = pickRecordLabel(product);
  const basePrice = numericPrice(product);
  const unit = measuredUnit(product['unit_of_measure'])?.id;
  const money = (n: number) => formatMoney(n, currency);
  const rawImage = typeof product['image_url'] === 'string' ? product['image_url'].trim() : '';
  const image = /^(?:https?:\/\/|\/|data:image\/)/i.test(rawImage) ? rawImage : '';

  const matrix = useMemo(() => buildVariantMatrix(product, variants), [product, variants]);
  const [axisFilter, setAxisFilter] = useState<Readonly<Record<string, string>>>({});
  const [search, setSearch] = useState('');
  const [selectedId, setSelectedId] = useState<string>(() => currentVariantId ?? '');
  const [quantity, setQuantity] = useState(1);
  const [addedCount, setAddedCount] = useState(0);
  const searchRef = useRef<HTMLInputElement>(null);

  const filtered = useMemo(() => {
    const term = search.trim().toLowerCase();
    return variants.filter((variant) => {
      const id = String(variant.id ?? '');
      if (matrix) {
        const entry = matrix.entries.find((e) => e.variantId === id);
        for (const [axis, wanted] of Object.entries(axisFilter)) {
          if (wanted && entry?.attrs[axis] !== wanted) return false;
        }
      }
      if (!term) return true;
      return [pickRecordLabel(variant), variant['sku'], variant['barcode']].some((val) =>
        String(val ?? '')
          .toLowerCase()
          .includes(term),
      );
    });
  }, [variants, matrix, axisFilter, search]);

  const activeVariant =
    filtered.find((v) => String(v.id ?? '') === selectedId) ??
    (filtered.length === 1 ? filtered[0] : null);

  useEffect(() => {
    if (!open) return undefined;
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      const typing =
        target &&
        (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable);
      if (!typing && !event.altKey && !event.ctrlKey && !event.metaKey) {
        const digit = /^Digit([1-9])$/.exec(event.code)?.[1];
        const hit = digit ? filtered[Number(digit) - 1] : undefined;
        if (hit) {
          event.preventDefault();
          const hitId = String(hit.id ?? '');
          if (mode === 'swap') {
            onPick(hit, 1, false);
          } else if (selectedId === hitId) {
            onPick(hit, quantity, false);
          } else {
            setSelectedId(hitId);
          }
          return;
        }
      }
      if (event.key === 'Enter' && !event.shiftKey && activeVariant) {
        event.preventDefault();
        onPick(activeVariant, mode === 'swap' ? 1 : quantity, false);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, filtered, activeVariant, mode, onPick, quantity, selectedId]);

  const toggleAxis = (axisName: string, value: string) => {
    setAxisFilter((prev) => ({
      ...prev,
      [axisName]: prev[axisName] === value ? '' : value,
    }));
  };

  const commit = (variant: ErpRecord, keepOpen: boolean) => {
    const qty = mode === 'swap' ? 1 : Math.max(1, quantity);
    onPick(variant, qty, keepOpen);
    if (keepOpen) {
      setAddedCount((n) => n + qty);
      setQuantity(1);
    }
  };

  const hasFilters = Object.values(axisFilter).some(Boolean) || search.trim() !== '';

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="large"
      hue="emerald"
      title={
        mode === 'swap' ? `Swap variant · ${productLabel}` : `Choose variant · ${productLabel}`
      }
      subtitle={
        mode === 'swap'
          ? 'Pick a replacement option for this cart line'
          : `${countOf(variants.length, 'option')} · press 1–9 to pick or Enter to add`
      }
      leading={
        image ? (
          <img
            src={image}
            alt=""
            className="size-9 rounded-[var(--radius)] border border-edge object-cover"
          />
        ) : (
          <span
            aria-hidden="true"
            data-erp-hue={hueForName(productLabel)}
            className="grid size-9 place-items-center rounded-[var(--radius)] border border-edge bg-[var(--eh-soft)] text-xs font-semibold text-[var(--eh-ink)]"
          >
            {monogram(productLabel)}
          </span>
        )
      }
      headerActions={
        addedCount > 0 ? (
          <span
            role="status"
            className={cn(
              chromeText.xs,
              'inline-flex items-center gap-1 rounded-full bg-[var(--eh-soft)] px-2.5 py-1 font-semibold tabular-nums text-[var(--eh-ink)]',
            )}
          >
            <CheckIcon aria-hidden="true" className="size-3" />
            Added {addedCount}
          </span>
        ) : null
      }
      footer={
        <>
          {mode === 'add' && !unit && (
            <div className="me-auto flex items-center gap-1.5">
              <span className={cn(chromeText.xs, 'text-ink3')}>Qty</span>
              <div className="inline-flex items-center rounded-[var(--radius)] border border-edge bg-panel">
                <button
                  tabIndex={0}
                  type="button"
                  aria-label="Decrease quantity"
                  onClick={() => setQuantity((q) => Math.max(1, q - 1))}
                  className={cn(
                    focusRing,
                    'grid size-8 place-items-center text-ink2 hover:bg-panel2 hover:text-ink active:scale-[0.96]',
                  )}
                >
                  <MinusIcon className="size-3.5" />
                </button>
                <span className="min-w-8 text-center text-xs font-semibold tabular-nums text-ink">
                  {quantity}
                </span>
                <button
                  tabIndex={0}
                  type="button"
                  aria-label="Increase quantity"
                  onClick={() => setQuantity((q) => q + 1)}
                  className={cn(
                    focusRing,
                    'grid size-8 place-items-center text-ink2 hover:bg-panel2 hover:text-ink active:scale-[0.96]',
                  )}
                >
                  <PlusIcon className="size-3.5" />
                </button>
              </div>
              {[2, 3, 5].map((preset) => (
                <button
                  tabIndex={0}
                  key={preset}
                  type="button"
                  onClick={() => setQuantity(preset)}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'hidden h-8 rounded border px-2 font-medium tabular-nums sm:inline-flex sm:items-center',
                    quantity === preset
                      ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                      : 'border-edge bg-panel text-ink2 hover:border-[var(--eh-line)]',
                  )}
                >
                  ×{preset}
                </button>
              ))}
            </div>
          )}
          <ErpDialogCancel>{addedCount > 0 ? 'Done' : 'Cancel'}</ErpDialogCancel>
          {mode === 'add' && (
            <Btn
              size="sm"
              variant="ghost"
              disabled={!activeVariant}
              onClick={() => activeVariant && commit(activeVariant, true)}
            >
              Add &amp; keep picking
            </Btn>
          )}
          <Btn
            size="sm"
            variant="primary"
            disabled={!activeVariant}
            onClick={() => activeVariant && commit(activeVariant, false)}
          >
            {mode === 'swap'
              ? 'Swap variant'
              : activeVariant
                ? `Add${quantity > 1 ? ` ×${quantity}` : ''} · ${money(
                    (numericPrice(activeVariant) ?? basePrice ?? 0) * quantity,
                  )}`
                : 'Add to cart'}
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {(variants.length > 6 || matrix) && (
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-44 flex-1">
              <SearchIcon
                aria-hidden="true"
                className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
              />
              <TextInput
                ref={searchRef}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Filter options by name, SKU, or barcode…"
                aria-label="Filter variants"
                className="h-8 ps-8 text-xs"
              />
            </div>
            {hasFilters && (
              <Btn
                size="xs"
                variant="quiet"
                onClick={() => {
                  setAxisFilter({});
                  setSearch('');
                }}
              >
                Reset filters
              </Btn>
            )}
          </div>
        )}

        {matrix && (
          <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 p-2.5">
            {matrix.axes.map((axis) => (
              <div key={axis.name} className="flex flex-wrap items-center gap-1.5">
                <span className={cn(chromeText.xs, 'w-16 shrink-0 font-medium text-ink3')}>
                  {axis.name}
                </span>
                <div role="group" aria-label={axis.name} className="flex flex-wrap gap-1">
                  {axis.values.map((val) => {
                    const active = axisFilter[axis.name] === val;
                    return (
                      <button
                        tabIndex={0}
                        key={val}
                        type="button"
                        aria-pressed={active}
                        onClick={() => toggleAxis(axis.name, val)}
                        className={cn(
                          chromeText.xs,
                          focusRing,
                          'inline-flex min-h-7 items-center rounded-full border px-2.5 font-medium transition-[color,background-color,border-color,transform] duration-150 active:scale-[0.97]',
                          active
                            ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                            : 'border-edge bg-panel text-ink2 hover:border-[var(--eh-line)] hover:text-ink',
                        )}
                      >
                        {val}
                      </button>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        )}

        {filtered.length === 0 ? (
          <div className="flex flex-col items-center gap-2 rounded-[var(--radius)] border border-dashed border-edge py-8 text-center">
            <LayersIcon aria-hidden="true" className="size-6 text-ink3" />
            <p className={cn(chromeText.sm, 'm-0 font-medium text-ink')}>
              No options match this filter
            </p>
            <Btn
              size="xs"
              variant="quiet"
              onClick={() => {
                setAxisFilter({});
                setSearch('');
              }}
            >
              Show all {variants.length} options
            </Btn>
          </div>
        ) : (
          <ul
            aria-label={`Variants of ${productLabel}`}
            className="m-0 grid list-none grid-cols-1 gap-1.5 p-0 sm:grid-cols-2"
          >
            {filtered.map((variant, index) => {
              const id = String(variant.id ?? '');
              const title = pickRecordLabel(variant);
              const sku = typeof variant['sku'] === 'string' ? variant['sku'].trim() : '';
              const vPrice = numericPrice(variant);
              const shownPrice = vPrice ?? basePrice;
              const delta = variantDeltaText(vPrice, basePrice, money);
              const stock = readStock(stockByVariant, id);
              const out = stock !== undefined && stock <= 0;
              const isSelected = activeVariant && String(activeVariant.id ?? '') === id;
              const isCurrent = mode === 'swap' && currentVariantId === id;
              const quickKey = index < 9 ? index + 1 : null;
              return (
                <li key={id}>
                  <button
                    type="button"
                    tabIndex={0}
                    aria-pressed={Boolean(isSelected)}
                    onClick={() => {
                      if (mode === 'swap') {
                        commit(variant, false);
                      } else if (selectedId === id) {
                        commit(variant, false);
                      } else {
                        setSelectedId(id);
                      }
                    }}
                    onDoubleClick={() => commit(variant, false)}
                    className={cn(
                      focusRing,
                      'flex min-h-14 w-full items-center gap-2.5 rounded-[var(--radius)] border px-3 py-2 text-start transition-[color,background-color,border-color,transform] duration-150 active:scale-[0.99]',
                      isSelected
                        ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] ring-1 ring-accent/30'
                        : 'border-edge bg-panel hover:border-[var(--eh-line)] hover:bg-panel2/60',
                      out && 'opacity-70',
                    )}
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-1.5">
                        <span className={cn(chromeText.sm, 'truncate font-medium text-ink')}>
                          <bdi dir="auto">{title}</bdi>
                        </span>
                        {isCurrent && (
                          <span className={cn(chromeText.xs, 'rounded bg-panel2 px-1.5 text-ink2')}>
                            Current
                          </span>
                        )}
                      </div>
                      <div
                        className={cn(
                          chromeText.xs,
                          'mt-0.5 flex flex-wrap items-center gap-x-2 text-ink3',
                        )}
                      >
                        {sku && <span className="truncate font-mono">{sku}</span>}
                        {stock !== undefined && Number.isFinite(stock) && (
                          <span
                            className={cn(
                              'tabular-nums font-medium',
                              stock <= 0 ? 'text-bad' : stock <= 5 ? 'text-warn' : 'text-good',
                            )}
                          >
                            {stock <= 0
                              ? 'Out of stock'
                              : `${formatQuantity(stock)}${unit ? ` ${unit}` : ''} left`}
                          </span>
                        )}
                      </div>
                    </div>
                    <div className="flex shrink-0 flex-col items-end gap-0.5">
                      <span className={cn(chromeText.sm, 'font-semibold tabular-nums text-ink')}>
                        {shownPrice !== null ? money(shownPrice) : 'Price unavailable'}
                        {unit && shownPrice !== null && (
                          <span className="font-normal text-ink3">/{unit}</span>
                        )}
                      </span>
                      {delta && (
                        <span
                          className={cn(
                            chromeText.xs,
                            'inline-flex items-center gap-0.5 text-[var(--eh-ink)] tabular-nums',
                          )}
                        >
                          <SparklesIcon aria-hidden="true" className="size-3" />
                          {delta}
                        </span>
                      )}
                    </div>
                    {quickKey && (
                      <kbd className="inline-flex size-5 shrink-0 items-center justify-center rounded border border-edge bg-panel2 font-mono text-xs text-ink3">
                        {quickKey}
                      </kbd>
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </ErpDialog>
  );
}
