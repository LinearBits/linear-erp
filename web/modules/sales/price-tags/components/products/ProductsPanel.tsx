import {
  useContext,
  useDeferredValue,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from 'react';
import type { JSX } from 'react';
import {
  BadgePercent,
  FileUp,
  ImagePlus,
  Package,
  PackageOpen,
  Plus,
  SearchX,
  Sparkles,
  Trash2,
  Upload,
  Wand2,
  X,
} from 'lucide-react';
import { usePageKeys } from '@erp/components/pageKeys';
import { countOf, formatCount } from '@erp/kit/format';
import { announce } from '@linearbits/sdk/ui';
import type { Product } from '../../types';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import { sampleProducts } from '../../store/defaults';
import { copiesFor } from '../../lib/sheetItems';
import { tooltipProps } from '../app/useTooltip';
import {
  copiesKeyStep,
  focusAfterRemoval,
  isProductSort,
  isProductViewMode,
  moreRowsNote,
  newProduct,
  nextRowIndex,
  productCopy,
  productFigures,
  searchListing,
  resultSummary,
  selectRange,
  sortProducts,
  stepCopies,
  tagCountsByProduct,
  toggleInSet,
  type ProductSort,
  type ProductViewMode,
} from './productList';
import { dragHasFiles, productsDragKind, productsDropAction } from '../design/designPanelModel';
import { AdjustPricesPopover } from './AdjustPricesPopover';
import { ExportProductsPopover } from './ExportProductsPopover';
import { downloadProductsFile } from './productsExport';
import { ProductEditDialog } from './ProductEditDialog';
import { ProductEditForm } from './ProductEditForm';
import { GeneratePopover } from './GeneratePopover';
import { ProductCard, ProductCompactRow, ProductRow } from './ProductListViews';
import { CatalogImportContext } from './catalogImportContext';
import { ProductsHeader, ProductsListControls } from './ProductsToolbar';
import '../design/designPanel.css';
import './products.css';

export { GeneratePopover, ProductEditForm };

const MAX_VISIBLE_ROWS = 300;

const SORT_STORAGE_KEY = 'lb.erp.price-tags.product-sort:v1';
const VIEW_MODE_STORAGE_KEY = 'lb.erp.price-tags.product-view-mode:v1';

/** A list choice remembered in this browser, or the fallback when storage is blocked. */
function loadChoice<T extends string>(
  key: string,
  accepts: (value: unknown) => value is T,
  fallback: T,
): T {
  try {
    if (typeof window === 'undefined') return fallback;
    const stored = window.localStorage.getItem(key);
    return accepts(stored) ? stored : fallback;
  } catch {
    return fallback;
  }
}

function saveChoice(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // Storage can be blocked; the choice simply is not remembered.
  }
}

/**
 * Downloads every product, in list order, as a CSV named after the project.
 * The file starts with a byte order mark: without one, Excel reads it in the
 * Windows code page and garbles Arabic names.
 */
export function downloadProductsCsv(): void {
  const { products, productOrder, settings, meta } = useProjectStore.getState();
  void downloadProductsFile(
    {
      products: orderedProducts({ products, productOrder }),
      currency: settings.currency,
      locale: settings.locale,
      projectName: meta.name,
    },
    'csv',
  );
}

interface UndoNotice {
  text: string;
  snapshot: unknown;
}

/** What a file drag over the panel will do, shown while it is held there. */
export function ProductsDropCard({ kind }: { kind: 'photos' | 'prices' }): JSX.Element {
  const photos = kind === 'photos';
  return (
    <div className="products-panel__drop" aria-hidden="true">
      <div className="products-panel__drop-card">
        <span className="import-drop__icon">
          {photos ? <ImagePlus size={20} /> : <FileUp size={20} />}
        </span>
        <strong>{photos ? 'Drop photos to match them' : 'Drop a price list to import it'}</strong>
        <span>
          {photos
            ? 'By barcode, SKU or product name in each file name'
            : 'A CSV or TSV from Excel, Google Sheets or your POS'}
        </span>
      </div>
    </div>
  );
}

export function ProductsPanel({
  onOpenImport,
  onMatchPhotos,
  openProductId = null,
  openProductIsNew = false,
  onProductOpened,
  pageKeys = false,
  searchState,
}: {
  /** Opens the CSV import, from dropped files if given; onImported receives the result line. */
  onOpenImport(onImported: (notice: string) => void, files?: readonly File[]): void;
  /** Opens the photo matching review for these files; onImported receives the result line. */
  onMatchPhotos(files: File[], onImported: (notice: string) => void): void;
  /** Expands and focuses this product, then reports it through onProductOpened. */
  openProductId?: string | null | undefined;
  /** The product was just added: its name takes focus, as after Add product. */
  openProductIsNew?: boolean | undefined;
  onProductOpened?: (() => void) | undefined;
  /** The list is the screen's main content: "/" focuses the search and "n" adds a product. */
  pageKeys?: boolean | undefined;
  /** The search text and its setter when the page keeps it (in the URL); local otherwise. */
  searchState?: readonly [string, (search: string) => void] | undefined;
}): JSX.Element {
  const baseId = useId();
  const importFromCatalog = useContext(CatalogImportContext);
  const products = useProjectStore((state) => state.products);
  const productOrder = useProjectStore((state) => state.productOrder);
  const ordered = useMemo(
    () => orderedProducts({ products, productOrder }),
    [products, productOrder],
  );
  const settings = useProjectStore((state) => state.settings);
  const nodes = useProjectStore((state) => state.nodes);
  const historyTop = useProjectStore((state) => state.past[state.past.length - 1]);
  const addProduct = useProjectStore((state) => state.addProduct);
  const upsertProducts = useProjectStore((state) => state.upsertProducts);
  const updateProduct = useProjectStore((state) => state.updateProduct);
  const removeProducts = useProjectStore((state) => state.removeProducts);

  const localSearch = useState('');
  const [search, setSearch] = searchState ?? localSearch;
  const listedSearch = useDeferredValue(search);
  const [sort, setSort] = useState<ProductSort>(() =>
    loadChoice(SORT_STORAGE_KEY, isProductSort, 'manual'),
  );
  const [viewMode, setViewMode] = useState<ProductViewMode>(() =>
    loadChoice(VIEW_MODE_STORAGE_KEY, isProductViewMode, 'list'),
  );
  const [dialogProductId, setDialogProductId] = useState<string | null>(null);
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [newProductId, setNewProductId] = useState<string | null>(null);
  const [generateOpen, setGenerateOpen] = useState(false);
  const [adjustOpen, setAdjustOpen] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [anchorId, setAnchorId] = useState<string | null>(null);
  const [focusIndex, setFocusIndex] = useState(0);
  const [notice, setNotice] = useState<UndoNotice | null>(null);
  const [dropKind, setDropKind] = useState<'photos' | 'prices' | null>(null);
  const dragDepth = useRef(0);
  const searchRef = useRef<HTMLInputElement>(null);
  const selectAllRef = useRef<HTMLInputElement>(null);
  const rowRefs = useRef(new Map<string, HTMLButtonElement>());
  const adjustButtonRef = useRef<HTMLButtonElement>(null);
  const exportButtonRef = useRef<HTMLButtonElement>(null);
  const emptyActionRef = useRef<HTMLButtonElement>(null);

  const tagCounts = useMemo(() => tagCountsByProduct(nodes), [nodes]);
  const openId = viewMode === 'list' ? expandedId : null;
  const { listed, matchIds } = useMemo(
    () => searchListing(ordered, listedSearch, openId),
    [ordered, listedSearch, openId],
  );
  const matchCount = matchIds.size;
  const filtered = useMemo(
    () => sortProducts(listed, sort, settings.locale, settings),
    [listed, sort, settings],
  );
  /** The rows the search matched; an open row that doesn't is left out. */
  const matching = useMemo(
    () => filtered.filter((product) => matchIds.has(product.id)),
    [filtered, matchIds],
  );
  const visible = filtered.slice(0, MAX_VISIBLE_ROWS);
  if (openId && !visible.some((product) => product.id === openId)) {
    const expanded = filtered.find((product) => product.id === openId);
    if (expanded) visible.push(expanded);
  }
  const hiddenCount = filtered.length - visible.length;
  const activeIndex = Math.min(focusIndex, Math.max(0, visible.length - 1));

  const selectedIds = useMemo(
    () => ordered.filter((product) => selected.has(product.id)).map((product) => product.id),
    [ordered, selected],
  );
  const selectedCount = selectedIds.length;
  const allShownSelected =
    matching.length > 0 && matching.every((product) => selected.has(product.id));
  const someShownSelected = matching.some((product) => selected.has(product.id));

  useEffect(() => {
    if (selectAllRef.current) {
      selectAllRef.current.indeterminate = someShownSelected && !allShownSelected;
    }
  }, [someShownSelected, allShownSelected]);

  useEffect(() => {
    if (selectedCount === 0) setAdjustOpen(false);
  }, [selectedCount]);

  useEffect(() => {
    if (notice === null) return;
    const timer = window.setTimeout(() => setNotice(null), 8000);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const productOpenedRef = useRef(onProductOpened);
  productOpenedRef.current = onProductOpened;
  const openAsNewRef = useRef(openProductIsNew);
  openAsNewRef.current = openProductIsNew;
  useEffect(() => {
    if (!openProductId) return;
    if (!useProjectStore.getState().products[openProductId]) {
      productOpenedRef.current?.();
      return;
    }
    const isNew = openAsNewRef.current;
    setNewProductId(isNew ? openProductId : null);
    setExpandedId(openProductId);
    const frame = window.requestAnimationFrame(() => {
      const row = rowRefs.current.get(openProductId);
      if (!isNew) row?.focus({ preventScroll: true });
      row?.scrollIntoView?.({ block: 'nearest' });
      productOpenedRef.current?.();
    });
    return () => window.cancelAnimationFrame(frame);
  }, [openProductId]);

  useEffect(() => {
    if (!expandedId) return;
    rowRefs.current.get(expandedId)?.scrollIntoView?.({ block: 'nearest', behavior: 'smooth' });
  }, [expandedId]);

  const focusRow = (index: number) => {
    const product = visible[index];
    if (!product) return;
    setFocusIndex(index);
    const element = rowRefs.current.get(product.id);
    element?.focus();
    element?.scrollIntoView?.({ block: 'nearest' });
  };

  const changeSort = (next: ProductSort) => {
    setSort(next);
    saveChoice(SORT_STORAGE_KEY, next);
  };

  const changeViewMode = (next: ProductViewMode) => {
    setViewMode(next);
    saveChoice(VIEW_MODE_STORAGE_KEY, next);
  };

  const clearSearch = () => {
    setSearch('');
    searchRef.current?.focus();
  };

  const addNew = () => {
    const id = addProduct(newProduct());
    setNewProductId(id);
    setExpandedId(id);
    // Only the list view opens a row in place; cards and compact rows edit in the dialog.
    if (viewMode !== 'list') setDialogProductId(id);
  };

  usePageKeys({ n: { run: addNew, label: 'Add product' } }, pageKeys);

  const rememberUndo = (text: string) => {
    const state = useProjectStore.getState();
    setNotice({ text, snapshot: state.past[state.past.length - 1] });
  };

  const openImport = () => onOpenImport(rememberUndo);
  const openCatalogImport = importFromCatalog ? () => importFromCatalog(rememberUndo) : null;

  const matchPhotos = (files: File[]) => {
    if (files.length === 0) return;
    onMatchPhotos(files, rememberUndo);
  };

  const deleteSelected = () => {
    if (selectedIds.length === 0) return;
    const count = selectedIds.length;
    removeProducts(selectedIds);
    setSelected(new Set());
    if (expandedId && selectedIds.includes(expandedId)) setExpandedId(null);
    rememberUndo(`Deleted ${countOf(count, 'product')}.`);
  };

  const undoNotice = () => {
    const state = useProjectStore.getState();
    if (notice && state.past[state.past.length - 1] === notice.snapshot) {
      state.undo();
    }
    setNotice(null);
  };

  const toggleRowSelection = (id: string, extend: boolean) => {
    const orderIds = visible.map((product) => product.id);
    setSelected((current) =>
      extend ? selectRange(orderIds, anchorId, id, current) : toggleInSet(current, id),
    );
    setAnchorId(id);
  };

  const toggleAllShown = () => {
    const next = new Set(selected);
    if (allShownSelected) {
      for (const product of matching) next.delete(product.id);
    } else {
      for (const product of matching) next.add(product.id);
    }
    setSelected(next);
    const count = ordered.filter((product) => next.has(product.id)).length;
    announce(count === 0 ? 'No products selected.' : `${countOf(count, 'product')} selected.`);
  };

  /** The bar's buttons leave with the selection, so focus moves to the list first. */
  const deleteFromBar = () => {
    const nextId = focusAfterRemoval(
      visible.map((candidate) => candidate.id),
      activeIndex,
      new Set(selectedIds),
    );
    deleteSelected();
    window.requestAnimationFrame(() => {
      const row = nextId === null ? undefined : rowRefs.current.get(nextId);
      (row ?? searchRef.current ?? emptyActionRef.current)?.focus();
    });
  };

  const clearSelectionFromBar = () => {
    setSelected(new Set());
    const selectAll = selectAllRef.current;
    (selectAll && !selectAll.disabled ? selectAll : searchRef.current)?.focus();
  };

  const onRowKeyDown = (
    event: KeyboardEvent<HTMLButtonElement>,
    index: number,
    product: Product,
  ) => {
    const next = nextRowIndex(index, event.key, visible.length);
    if (next !== null) {
      event.preventDefault();
      event.stopPropagation();
      if (event.shiftKey && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
        const target = visible[next];
        if (target) {
          const orderIds = visible.map((candidate) => candidate.id);
          setSelected((current) =>
            selectRange(orderIds, anchorId ?? product.id, target.id, current),
          );
          if (anchorId === null) setAnchorId(product.id);
        }
      }
      focusRow(next);
      return;
    }
    const meta = event.metaKey || event.ctrlKey || event.altKey;
    const copiesStep = meta ? null : copiesKeyStep(event.key);
    if (copiesStep !== null) {
      event.preventDefault();
      event.stopPropagation();
      const { copiesPerProduct } = useProjectStore.getState().sheet;
      const next = stepCopies(product.copies, copiesPerProduct, copiesStep);
      if (next !== copiesFor(product, copiesPerProduct))
        updateProduct(product.id, { copies: next });
      return;
    }
    if (!meta && event.key.toLowerCase() === 'x') {
      event.preventDefault();
      event.stopPropagation();
      toggleRowSelection(product.id, event.shiftKey);
      return;
    }
    if (event.key === 'Escape') {
      event.stopPropagation();
      if (expandedId === product.id) setExpandedId(null);
      else if (selectedCount > 0) setSelected(new Set());
      return;
    }
    if (event.key === 'Delete' || event.key === 'Backspace') {
      event.stopPropagation();
      if (selectedCount > 0) {
        event.preventDefault();
        const nextId = focusAfterRemoval(
          visible.map((candidate) => candidate.id),
          index,
          new Set(selectedIds),
        );
        deleteSelected();
        if (nextId !== null) {
          window.requestAnimationFrame(() => rowRefs.current.get(nextId)?.focus());
        }
      }
      return;
    }
    if (meta && event.key.toLowerCase() === 'a') {
      event.preventDefault();
      event.stopPropagation();
      toggleAllShown();
    }
  };

  const generateHint =
    nodes.length === 0
      ? 'Design a label first — the generator copies an existing design'
      : ordered.length === 0
        ? 'Add products first'
        : undefined;

  const listHintId = `${baseId}-list-hint`;

  return (
    <div
      className={`products-panel${selectedCount > 0 ? ' has-selection' : ''}`}
      onDragEnter={(event) => {
        if (!dragHasFiles([...event.dataTransfer.types])) return;
        event.preventDefault();
        dragDepth.current += 1;
        const kind = productsDragKind([...event.dataTransfer.items]);
        if (kind) setDropKind(kind);
      }}
      onDragOver={(event) => {
        if (!dragHasFiles([...event.dataTransfer.types])) return;
        event.preventDefault();
        event.dataTransfer.dropEffect = 'copy';
      }}
      onDragLeave={() => {
        dragDepth.current = Math.max(0, dragDepth.current - 1);
        if (dragDepth.current === 0) setDropKind(null);
      }}
      onDrop={(event) => {
        if (!dragHasFiles([...event.dataTransfer.types])) return;
        event.preventDefault();
        dragDepth.current = 0;
        setDropKind(null);
        const files = [...event.dataTransfer.files];
        const action = productsDropAction(files);
        if (action === 'photos') matchPhotos(files);
        else if (action === 'import') onOpenImport(rememberUndo, files);
      }}
    >
      {dropKind ? <ProductsDropCard kind={dropKind} /> : null}
      <div className="products-panel__top">
        <ProductsHeader
          hasProducts={ordered.length > 0}
          exportOpen={exportOpen}
          exportButtonRef={exportButtonRef}
          addShortcut={pageKeys}
          onAdd={addNew}
          onImport={openImport}
          onImportCatalog={openCatalogImport}
          onMatchPhotos={matchPhotos}
          onToggleExport={() => setExportOpen((open) => !open)}
        />

        {ordered.length > 0 && (
          <ProductsListControls
            listId={`${baseId}-list`}
            searchRef={searchRef}
            search={search}
            slashFocus={pageKeys}
            onSearchChange={setSearch}
            onClearSearch={clearSearch}
            onFocusFirst={() => focusRow(0)}
            onOpenOnlyMatch={() => {
              const shown =
                listedSearch === search ? visible : searchListing(ordered, search, openId).listed;
              if (shown.length !== 1) return false;
              setExpandedId(shown[0]!.id);
              return true;
            }}
            selectAllRef={selectAllRef}
            allShownSelected={allShownSelected}
            canSelect={matching.length > 0}
            onToggleAll={toggleAllShown}
            summary={resultSummary(matchCount, ordered.length)}
            viewMode={viewMode}
            onViewModeChange={changeViewMode}
            sort={sort}
            onSortChange={changeSort}
          />
        )}
      </div>

      {ordered.length === 0 ? (
        <div className="products-panel__empty">
          <span className="products-panel__empty-icon" aria-hidden="true">
            <PackageOpen size={22} />
          </span>
          <strong>No products yet</strong>
          <p>Import your price list or start from a sample to see your tags fill themselves in.</p>
          <div className="products-panel__empty-actions">
            <button
              ref={emptyActionRef}
              type="button"
              className="button button--primary"
              onClick={openImport}
            >
              <Upload size={14} aria-hidden="true" />
              Import CSV
            </button>
            {openCatalogImport ? (
              <button type="button" className="button" onClick={openCatalogImport}>
                <Package size={14} aria-hidden="true" />
                Import from Catalog
              </button>
            ) : null}
            <button
              type="button"
              className="button"
              onClick={() => upsertProducts(sampleProducts())}
            >
              <Sparkles size={14} aria-hidden="true" />
              Load sample products
            </button>
            <button type="button" className="products-panel__text-button" onClick={addNew}>
              <Plus size={13} aria-hidden="true" />
              Add a product by hand
            </button>
          </div>
        </div>
      ) : (
        <div
          id={`${baseId}-list`}
          className="products-panel__list"
          role="list"
          aria-label="Products"
          aria-describedby={listHintId}
        >
          <p id={listHintId} className="lp-sr-only">
            Use the up and down arrow keys to move between products, Enter to edit, X to select,
            Delete to remove the selected products, and plus or minus to change print copies.
          </p>
          {matching.length === 0 && (
            <div className="products-panel__no-results" role="status">
              <span className="products-panel__empty-icon" aria-hidden="true">
                <SearchX size={20} />
              </span>
              <strong>No matches for “{listedSearch.trim()}”</strong>
              <p>Try a product name, SKU, barcode or category.</p>
              <button type="button" className="button button--small" onClick={clearSearch}>
                Clear search
              </button>
            </div>
          )}
          {viewMode === 'grid' ? (
            <div className="products-panel__grid">
              {visible.map((product) => (
                <ProductCard
                  key={product.id}
                  product={product}
                  figures={productFigures(product, settings, tagCounts)}
                  settings={settings}
                  selected={selected.has(product.id)}
                  onToggleSelect={(extend) => toggleRowSelection(product.id, extend)}
                  onOpenDialog={() => setDialogProductId(product.id)}
                  onDuplicate={() => setDialogProductId(addProduct(productCopy(product, products)))}
                />
              ))}
            </div>
          ) : viewMode === 'compact' ? (
            <div className="products-panel__compact-list">
              {visible.map((product) => (
                <ProductCompactRow
                  key={product.id}
                  product={product}
                  figures={productFigures(product, settings, tagCounts)}
                  settings={settings}
                  selected={selected.has(product.id)}
                  onToggleSelect={(extend) => toggleRowSelection(product.id, extend)}
                  onOpenDialog={() => setDialogProductId(product.id)}
                />
              ))}
            </div>
          ) : (
            <div className="products-panel__rows">
              {visible.map((product, index) => {
                const expanded = product.id === expandedId;
                const formId = `${baseId}-form-${product.id}`;
                return (
                  <ProductRow
                    key={product.id}
                    product={product}
                    figures={productFigures(product, settings, tagCounts)}
                    settings={settings}
                    selected={selected.has(product.id)}
                    expanded={expanded}
                    outsideSearch={!matchIds.has(product.id)}
                    search={listedSearch}
                    tabbable={index === activeIndex}
                    formId={formId}
                    rowRef={(element) => {
                      if (element) rowRefs.current.set(product.id, element);
                      else rowRefs.current.delete(product.id);
                    }}
                    onFocus={() => setFocusIndex(index)}
                    onKeyDown={(event) => onRowKeyDown(event, index, product)}
                    onSummaryClick={(event) => {
                      if (event.shiftKey) {
                        toggleRowSelection(product.id, true);
                        return;
                      }
                      setNewProductId(null);
                      setExpandedId(expanded ? null : product.id);
                    }}
                    onToggleSelect={(extend) => toggleRowSelection(product.id, extend)}
                    onOpenDialog={() => setDialogProductId(product.id)}
                  >
                    {expanded && (
                      <ProductEditForm
                        id={formId}
                        product={product}
                        autoFocusName={product.id === newProductId}
                        onOpenDialog={() => setDialogProductId(product.id)}
                        onDuplicated={(id) => {
                          setNewProductId(id);
                          setExpandedId(id);
                        }}
                        onDeleted={(removed) => {
                          setExpandedId(null);
                          rememberUndo(`Deleted “${removed.name || 'product'}”.`);
                        }}
                      />
                    )}
                  </ProductRow>
                );
              })}
            </div>
          )}
          {hiddenCount > 0 && (
            <div className="products-panel__more">{moreRowsNote(hiddenCount, listedSearch)}</div>
          )}
        </div>
      )}

      {ordered.length > 0 || notice ? (
        <div className="products-panel__footer" data-print="hide">
          {notice ? (
            <div className="lp-note lp-note--neutral" role="status">
              <span className="lp-note__body">
                <span>{notice.text}</span>
                {historyTop === notice.snapshot ? (
                  <button type="button" className="lp-note__action" onClick={undoNotice}>
                    Undo
                  </button>
                ) : null}
              </span>
              <button
                type="button"
                className="lp-note__dismiss"
                aria-label="Dismiss message"
                {...tooltipProps('Dismiss')}
                onClick={() => setNotice(null)}
              >
                <X size={12} aria-hidden="true" />
              </button>
            </div>
          ) : null}
          {generateOpen && !generateHint && (
            <GeneratePopover
              selectedIds={selectedIds}
              onDone={(generated) => {
                setGenerateOpen(false);
                if (generated > 0) {
                  setSelected(new Set());
                  rememberUndo(`Generated ${countOf(generated, 'tag')} on the canvas.`);
                }
              }}
            />
          )}
          {exportOpen && ordered.length > 0 ? (
            <ExportProductsPopover
              onDone={(text) => {
                setExportOpen(false);
                exportButtonRef.current?.focus();
                // Nothing changed in the project, so the notice has no undo.
                if (text) setNotice({ text, snapshot: null });
              }}
            />
          ) : null}
          {adjustOpen && selectedCount > 0 ? (
            <AdjustPricesPopover
              selectedIds={selectedIds}
              onDone={(text) => {
                setAdjustOpen(false);
                adjustButtonRef.current?.focus();
                if (text) rememberUndo(text);
              }}
            />
          ) : null}
          {selectedCount > 0 ? (
            <div className="products-panel__selection">
              <span>
                <strong>{formatCount(selectedCount)}</strong> selected
              </span>
              <button
                ref={adjustButtonRef}
                type="button"
                className="products-panel__selection-action"
                aria-expanded={adjustOpen}
                title="Raise, lower or set prices, or start and end a sale"
                onClick={() => {
                  setGenerateOpen(false);
                  setAdjustOpen((open) => !open);
                }}
              >
                <BadgePercent size={14} aria-hidden="true" />
                Adjust prices
              </button>
              <button
                type="button"
                className="products-panel__icon-button products-panel__icon-button--danger"
                aria-label={`Delete ${countOf(selectedCount, 'selected product')}`}
                {...tooltipProps('Delete selected', 'del')}
                onClick={deleteFromBar}
              >
                <Trash2 size={14} aria-hidden="true" />
              </button>
              <button
                type="button"
                className="products-panel__icon-button"
                aria-label="Clear selection"
                {...tooltipProps('Clear selection', 'esc')}
                onClick={clearSelectionFromBar}
              >
                <X size={14} aria-hidden="true" />
              </button>
            </div>
          ) : null}
          {ordered.length > 0 ? (
            <button
              type="button"
              className="button button--primary"
              disabled={Boolean(generateHint)}
              title={generateHint}
              aria-expanded={generateOpen}
              onClick={() => {
                setAdjustOpen(false);
                setGenerateOpen((open) => !open);
              }}
            >
              <Wand2 size={14} aria-hidden="true" />
              {selectedCount > 0
                ? `Generate tags for ${formatCount(selectedCount)}`
                : 'Generate tags'}
            </button>
          ) : null}
        </div>
      ) : null}
      <ProductEditDialog
        key={dialogProductId ?? 'closed'}
        open={dialogProductId !== null}
        productId={dialogProductId}
        onClose={() => setDialogProductId(null)}
        onDuplicated={setDialogProductId}
        onDeleted={(removed) => {
          setDialogProductId(null);
          rememberUndo(`Deleted “${removed.name || 'product'}”.`);
        }}
      />
    </div>
  );
}
