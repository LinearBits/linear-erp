import { useEffect, useId, useMemo, useRef, useState } from 'react';
import type { JSX } from 'react';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  LoaderCircleIcon,
  PackageIcon,
  SearchIcon,
  XIcon,
} from 'lucide-react';
import { useUnsavedChanges } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useModalDialog } from '../hooks/useModalDialog';
import { useProjectStore } from '../store/projectStore';
import { tooltipProps } from '../components/app/useTooltip';
import {
  CATALOG_IMPORT_CAP,
  CATALOG_PRODUCT_FIELDS,
  CATALOG_SEARCH_FIELDS,
  CATALOG_TILL_FILTER,
  catalogCurrencyNote,
  catalogImportNotice,
  catalogSkippedNote,
  hasVariants,
  importedCatalogProducts,
  productsFromCatalog,
  sellsAtTill,
  tillProducts,
} from './catalogProducts';
import {
  catalogErrorText,
  readMatchingProducts,
  readTillPrices,
  withVariantsAndNames,
} from './catalogRead';
import './catalogImport.css';

const PAGE_SIZE = 50;

/**
 * Pulls products and prices from the workspace's ERP Catalog into the open
 * project's product list: search, pick rows across pages (or take every
 * match), and import. Products keep a Catalog id, so importing again
 * refreshes them instead of adding copies.
 */
export function CatalogImportDialog({
  workspaceCurrency,
  tillPricing,
  onImported,
  onClose,
}: {
  workspaceCurrency: string | undefined;
  /** The workspace runs the till, so tags print the price it charges. */
  tillPricing: boolean;
  onImported(notice: string): void;
  onClose(): void;
}): JSX.Element {
  const baseId = useId();
  const searchRef = useRef<HTMLInputElement>(null);
  const projectCurrency = useProjectStore((state) => state.settings.currency);
  const existing = useProjectStore((state) => state.products);
  const imported = useMemo(() => importedCatalogProducts(existing), [existing]);

  const [draft, setDraft] = useState('');
  const [query, setQuery] = useState('');
  const [page, setPage] = useState(1);
  const [picked, setPicked] = useState<ReadonlyMap<string, ErpRecord>>(() => new Map());
  const [busy, setBusy] = useState<'picked' | 'all' | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const { guard, prompt } = useUnsavedChanges(picked.size > 0 && busy === null, {
    body: 'The products you picked have not been imported.',
  });
  const close = () => guard(onClose);
  const dialogRef = useModalDialog<HTMLDivElement>(true, close, searchRef);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setQuery(draft.trim());
      setPage(1);
    }, 250);
    return () => window.clearTimeout(timer);
  }, [draft]);

  useEffect(() => () => abortRef.current?.abort(), []);

  const list = useErpResource<EntityPage>(
    `entity:Product:price-tags-import:${query}:${page}`,
    (signal) =>
      listEntities('Product', {
        page,
        size: PAGE_SIZE,
        sort: 'name',
        q: query || undefined,
        searchFields: query ? CATALOG_SEARCH_FIELDS : undefined,
        filter: CATALOG_TILL_FILTER,
        fields: CATALOG_PRODUCT_FIELDS,
        signal,
      }),
  );
  const rows = useMemo(() => list.data?.items ?? [], [list.data]);
  const total = list.data?.total ?? 0;
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const first = total === 0 ? 0 : (page - 1) * PAGE_SIZE + 1;
  const last = Math.min(total, page * PAGE_SIZE);
  const pageIds = rows.map((row) => String(row.id));
  const allOnPage = pageIds.length > 0 && pageIds.every((id) => picked.has(id));
  const currencyNote = catalogCurrencyNote(workspaceCurrency, projectCurrency);
  const switchTo = currencyNote?.switchTo ?? null;

  const toggle = (row: ErpRecord) =>
    setPicked((current) => {
      const next = new Map(current);
      const id = String(row.id);
      if (next.has(id)) next.delete(id);
      else next.set(id, row);
      return next;
    });

  const togglePage = () =>
    setPicked((current) => {
      const next = new Map(current);
      for (const row of rows) {
        if (allOnPage) next.delete(String(row.id));
        else next.set(String(row.id), row);
      }
      return next;
    });

  const run = async (mode: 'picked' | 'all') => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setBusy(mode);
    setFailure(null);
    try {
      const { products, skipped } = tillProducts(
        mode === 'picked'
          ? [...picked.values()]
          : await readMatchingProducts(query, controller.signal),
      );
      const { entries, names } = await withVariantsAndNames(products, controller.signal);
      const tillPrices = tillPricing ? await readTillPrices(entries, controller.signal) : undefined;
      const store = useProjectStore.getState();
      const result = productsFromCatalog(
        entries,
        names,
        store.settings.currency,
        store.products,
        tillPrices,
      );
      if (result.products.length === 0) {
        setFailure(
          skipped > 0
            ? `Nothing to import. ${catalogSkippedNote(skipped)}`
            : 'Nothing to import: the Catalog has no matching products.',
        );
        setBusy(null);
        return;
      }
      store.upsertProducts(result.products);
      onImported(catalogImportNotice({ ...result, skipped }));
      onClose();
    } catch (error) {
      if (controller.signal.aborted) return;
      setFailure(catalogErrorText(error));
      setBusy(null);
    }
  };

  return (
    <div
      className="dialog-backdrop"
      role="presentation"
      onClick={(event) => {
        if (event.target === event.currentTarget && !busy) close();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog dialog--wide catalog-import"
        role="dialog"
        aria-modal="true"
        aria-labelledby={`${baseId}-title`}
        aria-describedby={`${baseId}-lede`}
      >
        <div className="dialog__header">
          <div className="catalog-import__heading">
            <span className="catalog-import__badge" aria-hidden="true">
              <PackageIcon size={16} />
            </span>
            <div>
              <h2 id={`${baseId}-title`}>Import from Catalog</h2>
              <p id={`${baseId}-lede`} className="catalog-import__lede">
                Products and prices from this workspace&rsquo;s Catalog. A product with variants
                imports one row per active variant. Only products the till sells are listed.
                {tillPricing ? ' Tags print the price the till charges, price lists included.' : ''}
              </p>
            </div>
          </div>
          <button
            type="button"
            className="dialog__close"
            onClick={close}
            aria-label="Close dialog"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} aria-hidden="true" />
          </button>
        </div>

        <div className="dialog__body catalog-import__body">
          <label className="catalog-import__search">
            <SearchIcon size={14} aria-hidden="true" />
            <span className="sr-only">Search the Catalog</span>
            <input
              ref={searchRef}
              className="input"
              type="search"
              value={draft}
              placeholder="Search by name, SKU or barcode"
              onChange={(event) => setDraft(event.target.value)}
            />
          </label>
          {currencyNote ? (
            <p className="catalog-import__note">
              {currencyNote.text}
              {switchTo ? (
                <>
                  {' '}
                  <button
                    tabIndex={0}
                    type="button"
                    className="button"
                    disabled={busy !== null}
                    onClick={() => useProjectStore.getState().setCurrency(switchTo)}
                  >
                    Print in {switchTo}
                  </button>
                </>
              ) : null}
            </p>
          ) : null}

          {list.error && !list.data ? (
            <div className="catalog-import__state" role="alert">
              <p>{list.error}</p>
              <button tabIndex={0} type="button" className="button" onClick={list.reload}>
                Try again
              </button>
            </div>
          ) : list.loading && !list.data ? (
            <div className="catalog-import__state" role="status">
              <LoaderCircleIcon size={18} className="catalog-import__spin" aria-hidden="true" />
              <p>Reading the Catalog…</p>
            </div>
          ) : rows.length === 0 ? (
            <div className="catalog-import__state" role="status">
              <p>
                {query
                  ? `No Catalog products match “${query}”.`
                  : 'The Catalog has no products the till sells yet.'}
              </p>
              {query ? (
                <button
                  tabIndex={0}
                  type="button"
                  className="button"
                  onClick={() => {
                    setDraft('');
                    searchRef.current?.focus();
                  }}
                >
                  Clear search
                </button>
              ) : null}
            </div>
          ) : (
            <div className="catalog-import__scroll">
              <table
                className="catalog-import__table"
                aria-label="Catalog products"
                aria-busy={list.loading}
              >
                <thead>
                  <tr>
                    <th scope="col" className="catalog-import__check">
                      <input
                        type="checkbox"
                        checked={allOnPage}
                        aria-label={allOnPage ? 'Clear this page' : 'Pick this page'}
                        onChange={togglePage}
                      />
                    </th>
                    <th scope="col">Product</th>
                    <th scope="col">SKU</th>
                    <th scope="col">Barcode</th>
                    <th scope="col" className="catalog-import__price">
                      Price
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => {
                    const id = String(row.id);
                    const inProject = imported.has(id);
                    return (
                      <tr
                        key={id}
                        className={picked.has(id) ? 'is-picked' : undefined}
                        onClick={(event) => {
                          if ((event.target as HTMLElement).closest('input')) return;
                          toggle(row);
                        }}
                      >
                        <td className="catalog-import__check">
                          <input
                            type="checkbox"
                            checked={picked.has(id)}
                            aria-label={`Pick ${str(row['name']) || 'product'}`}
                            onChange={() => toggle(row)}
                          />
                        </td>
                        <td>
                          <span className="catalog-import__name">
                            {str(row['name']) || 'Untitled product'}
                          </span>
                          {hasVariants(row) ? (
                            <span className="catalog-import__tag">Variants</span>
                          ) : null}
                          {sellsAtTill(row) ? null : (
                            <span className="catalog-import__tag">Not sold at the till</span>
                          )}
                          {inProject ? (
                            <span className="catalog-import__tag catalog-import__tag--in">
                              In this project
                            </span>
                          ) : null}
                        </td>
                        <td>{str(row['sku']) || '—'}</td>
                        <td>{str(row['barcode']) || '—'}</td>
                        <td className="catalog-import__price">
                          {formatMoney(num(row['price']), workspaceCurrency)}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>

        <div className="dialog__footer catalog-import__footer">
          {failure ? (
            <p className="dialog__error" role="alert">
              {failure}
            </p>
          ) : (
            <p className="dialog__hint" aria-live="polite">
              {total > 0
                ? `${formatCount(first)}–${formatCount(last)} of ${formatCount(total)}`
                : ''}
              {picked.size > 0 ? ` · ${formatCount(picked.size)} picked` : ''}
            </p>
          )}
          <div className="catalog-import__pager">
            <button
              tabIndex={0}
              type="button"
              className="products-panel__icon-button"
              aria-label="Previous page"
              disabled={page <= 1 || busy !== null}
              onClick={() => setPage((current) => Math.max(1, current - 1))}
            >
              <ChevronLeftIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
            </button>
            <button
              tabIndex={0}
              type="button"
              className="products-panel__icon-button"
              aria-label="Next page"
              disabled={page >= pages || busy !== null}
              onClick={() => setPage((current) => Math.min(pages, current + 1))}
            >
              <ChevronRightIcon size={15} aria-hidden="true" className="pt-flip-rtl" />
            </button>
          </div>
          <button
            tabIndex={0}
            type="button"
            className="button"
            disabled={total === 0 || busy !== null}
            onClick={() => void run('all')}
          >
            {busy === 'all' ? (
              <LoaderCircleIcon size={14} className="catalog-import__spin" aria-hidden="true" />
            ) : null}
            {total > CATALOG_IMPORT_CAP
              ? `Import first ${formatCount(CATALOG_IMPORT_CAP)}`
              : `Import all ${formatCount(total)}`}
          </button>
          <button
            tabIndex={0}
            type="button"
            className="button button--primary"
            disabled={picked.size === 0 || busy !== null}
            onClick={() => void run('picked')}
          >
            {busy === 'picked' ? (
              <LoaderCircleIcon size={14} className="catalog-import__spin" aria-hidden="true" />
            ) : null}
            {picked.size > 0 ? `Import ${formatCount(picked.size)} picked` : 'Import picked'}
          </button>
        </div>
      </div>
      {prompt}
    </div>
  );
}
