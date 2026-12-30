import { useEffect, useRef, useState, type RefObject } from 'react';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  Loader2Icon,
  PackageSearchIcon,
  PlusIcon,
  TagIcon,
  Trash2Icon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, showingOf } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { LABEL_PRODUCT_FIELDS } from '../lib/labelReads';
import { clampCopies, labelCode, type LabelItem, type LabelPreset } from '../lib/labels';
import { LabelSheet, ScaledPreview, type FaceOptions } from '../components/LabelSheet';

const RESULTS = 8;

/** Products found by name, SKU or barcode (the latest changed while the search is empty). */
export function AddProductsSection({
  adding,
  onAdd,
}: {
  readonly adding: string | null;
  readonly onAdd: (products: readonly ErpRecord[]) => void;
}) {
  const [query, setQuery] = useQueryParam('q', '');
  const [text, setText] = useState<string>(query);
  const written = useRef(query);
  useEffect(() => {
    if (query === written.current) return;
    written.current = query;
    setText(query);
  }, [query]);
  useEffect(() => {
    const next = text.trim();
    if (next === written.current) return undefined;
    const timer = window.setTimeout(() => {
      written.current = next;
      setQuery(next);
    }, 200);
    return () => window.clearTimeout(timer);
  }, [text, setQuery]);
  const clearSearch = () => {
    setText('');
    written.current = '';
    setQuery('');
  };
  const results = useErpResource(`entity:Product:catalog-labels:search:${query}`, (signal) =>
    listEntities('Product', {
      q: query,
      searchFields: ['name', 'sku', 'barcode'],
      size: RESULTS,
      sort: query ? undefined : '-updated_at',
      filter: { is_active: true },
      fields: LABEL_PRODUCT_FIELDS,
      signal,
    }),
  );
  const rows = results.data?.items ?? [];
  const busy = adding !== null || results.loading || text.trim() !== query;
  return (
    <ErpSection
      title="Add products"
      description="Active products; one with sizes or colors adds a label per variant."
      padded
      landmark
      bodyClassName="flex flex-col gap-[var(--erp-gap,0.5rem)]"
    >
      <SearchField
        value={text}
        onChange={setText}
        label="Search products"
        placeholder="Name, SKU or barcode"
        onClear={query && !rows.length ? undefined : clearSearch}
        slashFocus
      />
      {results.error ? (
        <LoadFailed
          bare
          title="Could not load products."
          error={results.error}
          onRetry={results.reload}
        />
      ) : !results.data ? (
        <div className="flex flex-col gap-1.5" role="status" aria-label="Searching products">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-9" />
          ))}
        </div>
      ) : rows.length === 0 && query ? (
        <NoMatches bare query={query} onClear={clearSearch} clearLabel="Clear search" />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={<PackageSearchIcon />}
          title="No active products yet"
          hint="Products marked active can be added here for labels."
        />
      ) : (
        <>
          {rows.length > 1 && (
            <Btn variant="quiet" size="sm" disabled={busy} onClick={() => onAdd(rows)}>
              {adding === 'all' ? 'Adding products…' : `Add all ${formatCount(rows.length)} shown`}
            </Btn>
          )}
          <ul
            className="flex flex-col divide-y divide-edge"
            aria-label="Products found"
            aria-busy={results.loading || undefined}
          >
            {rows.map((product) => {
              const id = String(product.id);
              const name = str(product['name']);
              const styled = str(product['product_type']) === 'variant';
              return (
                <li key={id} className="flex items-center gap-2 py-1.5">
                  <span className="min-w-0 flex-1">
                    <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                      {name || 'Unnamed product'}
                    </span>
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {[str(product['sku']), styled ? 'a label per variant' : '']
                        .filter(Boolean)
                        .join(' · ') || '—'}
                    </span>
                  </span>
                  <Btn
                    variant="ghost"
                    size="sm"
                    aria-label={`Add ${name || 'product'}`}
                    disabled={busy}
                    aria-busy={adding === id || undefined}
                    icon={
                      adding === id ? (
                        <Loader2Icon className="size-3.5 animate-spin motion-reduce:animate-none" />
                      ) : (
                        <PlusIcon className="size-3.5" />
                      )
                    }
                    onClick={() => onAdd([product])}
                  >
                    Add
                  </Btn>
                </li>
              );
            })}
          </ul>
          {results.data && results.data.total > rows.length && (
            <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
              {`${showingOf(rows.length, results.data.total, 'product')}. Search to narrow them down.`}
            </p>
          )}
        </>
      )}
    </ErpSection>
  );
}

function CopiesForAll({ onApply }: { readonly onApply: (copies: number) => void }) {
  const [copies, setCopies] = useState('');
  return (
    <form
      className="flex items-end gap-2 border-t border-edge px-3 py-2"
      onSubmit={(e) => {
        e.preventDefault();
        onApply(clampCopies(copies));
      }}
    >
      <Field label="Copies of every label" className="flex-1" dense>
        <TextInput
          type="number"
          min={0}
          max={500}
          inputMode="numeric"
          value={copies}
          onChange={(e) => setCopies(e.target.value)}
        />
      </Field>
      <Btn variant="ghost" size="sm" type="submit" disabled={copies === ''}>
        Apply
      </Btn>
    </form>
  );
}

/**
 * The labels to print, each with its copies and a remove button, then copies
 * for all. Removing a label moves focus to the remove button now in its
 * place, else the list (`boxRef`, also where a cleared list hands focus).
 */
export function LabelList({
  items,
  boxRef,
  onCopies,
  onRemove,
  onCopiesForAll,
}: {
  readonly items: readonly LabelItem[];
  readonly boxRef: RefObject<HTMLDivElement | null>;
  readonly onCopies: (key: string, copies: number) => void;
  readonly onRemove: (item: LabelItem) => void;
  readonly onCopiesForAll: (copies: number) => void;
}) {
  useFocusRescue(boxRef, { control: '[data-remove-label]' });
  return (
    <div ref={boxRef} tabIndex={-1} className="outline-none">
      {items.length === 0 ? (
        <EmptyState
          icon={<TagIcon />}
          title="No labels yet"
          hint="Add products above. A product with sizes or colors gets a label per variant."
        />
      ) : (
        <LabelRows
          items={items}
          onCopies={onCopies}
          onRemove={onRemove}
          onCopiesForAll={onCopiesForAll}
        />
      )}
    </div>
  );
}

function LabelRows({
  items,
  onCopies,
  onRemove,
  onCopiesForAll,
}: {
  readonly items: readonly LabelItem[];
  readonly onCopies: (key: string, copies: number) => void;
  readonly onRemove: (item: LabelItem) => void;
  readonly onCopiesForAll: (copies: number) => void;
}) {
  return (
    <>
      <ul className="divide-y divide-edge" aria-label="Labels to print">
        {items.map((item) => {
          const code = labelCode(item);
          const label = item.variantName ? `${item.name}, ${item.variantName}` : item.name;
          return (
            <li
              key={item.key}
              data-row-key={item.key}
              className="flex items-center gap-2 px-3 py-1.5"
            >
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                  {item.name}
                  {item.variantName && (
                    <span className="text-ink3">{` · ${item.variantName}`}</span>
                  )}
                </span>
                <span
                  className={cn(
                    chromeText.xs,
                    'block truncate',
                    code ? 'font-mono text-ink3' : 'text-warn',
                  )}
                >
                  {code || 'No barcode or SKU a scanner can read'}
                </span>
              </span>
              <label className="flex items-center gap-1">
                <span className="sr-only">{`Copies of ${label}`}</span>
                <input
                  type="number"
                  min={0}
                  max={500}
                  inputMode="numeric"
                  className={cn(INPUT_CLS, 'erp-num w-16')}
                  value={item.copies}
                  onChange={(e) => onCopies(item.key, clampCopies(e.target.value))}
                />
              </label>
              <Btn
                variant="quiet"
                size="sm"
                aria-label={`Remove ${label}`}
                data-remove-label=""
                icon={<Trash2Icon className="size-3.5" />}
                onClick={() => onRemove(item)}
              />
            </li>
          );
        })}
      </ul>
      <CopiesForAll onApply={onCopiesForAll} />
    </>
  );
}

/** "Sheet 2 of 3" with previous and next, for the preview's header. */
export function SheetPager({
  unit,
  page,
  count,
  onChange,
}: {
  readonly unit: 'Sheet' | 'Label';
  readonly page: number;
  readonly count: number;
  readonly onChange: (page: number) => void;
}) {
  return (
    <span role="group" aria-label="Browse sheets" className="flex items-center gap-1">
      <span className={cn(chromeText.xs, 'font-medium tabular-nums text-ink2')}>
        {`${unit} ${formatCount(page + 1)} of ${formatCount(count)}`}
      </span>
      {count > 1 && (
        <>
          <Btn
            variant="quiet"
            size="xs"
            aria-label="Previous sheet"
            disabled={page === 0}
            icon={<ChevronLeftIcon className="size-3.5 rtl:-scale-x-100" />}
            onClick={() => onChange(page - 1)}
          />
          <Btn
            variant="quiet"
            size="xs"
            aria-label="Next sheet"
            disabled={page >= count - 1}
            icon={<ChevronRightIcon className="size-3.5 rtl:-scale-x-100" />}
            onClick={() => onChange(page + 1)}
          />
        </>
      )}
    </span>
  );
}

/** The sheet in the inspector: what prints without a barcode, the scaled preview, and print advice. */
export function PreviewPane({
  cells,
  preset,
  options,
  noCode,
}: {
  readonly cells: readonly (LabelItem | null)[];
  readonly preset: LabelPreset;
  readonly options: FaceOptions;
  readonly noCode: number;
}) {
  return (
    <div className="flex flex-col gap-2 bg-panel2 p-[var(--erp-panel-pad,0.75rem)]">
      {noCode > 0 && (
        <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-1.5 text-ink2')}>
          <Chip tone="warn" icon={null}>
            {`${formatCount(noCode)} without a barcode`}
          </Chip>
          Their labels print without one: give them a barcode or a SKU in Latin letters and digits.
        </p>
      )}
      <ScaledPreview preset={preset}>
        <LabelSheet cells={cells} preset={preset} options={options} outline />
      </ScaledPreview>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {`Print at 100% scale (no "fit to page") so labels land on the sheet. ${preset.label}.`}
      </p>
    </div>
  );
}
