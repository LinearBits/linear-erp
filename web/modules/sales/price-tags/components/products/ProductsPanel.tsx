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
import { PackageIcon, PackageOpenIcon, PlusIcon, SparklesIcon, UploadIcon } from 'lucide-react';
import { usePageKeys } from '@erp/components/pageKeys';
import { countOf } from '@erp/kit/format';
import { announce } from '@linearbits/sdk/ui';
import type { Product } from '../../lib/types';
import { orderedProducts, useProjectStore } from '../../store/projectStore';
import { sampleProducts } from '../../store/defaults';
import { copiesFor } from '../../lib/sheetItems';
import {
  copiesKeyStep,
  focusAfterRemoval,
  isProductSort,
  isProductViewMode,
  newProduct,
  nextRowIndex,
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
import { ProductEditDialog } from './ProductEditDialog';
import { ProductEditForm } from './ProductEditForm';
import { GeneratePopover } from './GeneratePopover';
import { ProductsFooterBar, type UndoNotice } from './ProductsFooterBar';
import {
  ProductsDropCard,
  SORT_STORAGE_KEY,
  VIEW_MODE_STORAGE_KEY,
  loadChoice,
  saveChoice,
} from './productsPanelHelpers';
import { ProductsResultsView } from './ProductsResultsView';
import { CatalogImportContext } from './catalogImportContext';
import { ProductPages, useProductPages } from './ProductPages';
import { ProductsHeader, ProductsListControls } from './ProductsToolbar';
import '../design/designPanel.css';
import './products.css';

export { GeneratePopover, ProductEditForm, ProductsDropCard };
export { downloadProductsCsv } from './productsExport';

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
  const pages = useProductPages(filtered, matchIds, openId, listedSearch, sort);
  const { matching, visible } = pages;
  const panel = useRef<HTMLDivElement>(null);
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
      ref={panel}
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
                listedSearch === search ? listed : searchListing(ordered, search, openId).listed;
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
        <ProductPages
          pages={pages}
          selected={selected}
          onSelectAll={(ids) => setSelected((current) => new Set([...current, ...ids]))}
          onChange={() => {
            setExpandedId(null);
            setNewProductId(null);
            setAnchorId(null);
            setFocusIndex(0);
            if (panel.current) panel.current.scrollTop = 0;
          }}
        />
      </div>

      {ordered.length === 0 ? (
        <div className="products-panel__empty">
          <span className="products-panel__empty-icon" aria-hidden="true">
            <PackageOpenIcon size={22} />
          </span>
          <strong>No products yet</strong>
          <p>Import your price list or start from a sample to see your tags fill themselves in.</p>
          <div className="products-panel__empty-actions">
            <button
              tabIndex={0}
              ref={emptyActionRef}
              type="button"
              className="button button--primary"
              onClick={openImport}
            >
              <UploadIcon size={14} aria-hidden="true" />
              Import CSV
            </button>
            {openCatalogImport ? (
              <button tabIndex={0} type="button" className="button" onClick={openCatalogImport}>
                <PackageIcon size={14} aria-hidden="true" />
                Import from Catalog
              </button>
            ) : null}
            <button
              tabIndex={0}
              type="button"
              className="button"
              onClick={() => upsertProducts(sampleProducts())}
            >
              <SparklesIcon size={14} aria-hidden="true" />
              Load sample products
            </button>
            <button
              tabIndex={0}
              type="button"
              className="products-panel__text-button"
              onClick={addNew}
            >
              <PlusIcon size={13} aria-hidden="true" />
              Add a product by hand
            </button>
          </div>
        </div>
      ) : (
        <ProductsResultsView
          baseId={baseId}
          listHintId={listHintId}
          viewMode={viewMode}
          listedSearch={listedSearch}
          matchingCount={matching.length}
          visible={visible}
          products={products}
          settings={settings}
          tagCounts={tagCounts}
          selected={selected}
          expandedId={expandedId}
          newProductId={newProductId}
          matchIds={matchIds}
          activeIndex={activeIndex}
          rowRefs={rowRefs}
          clearSearch={clearSearch}
          toggleRowSelection={toggleRowSelection}
          setDialogProductId={setDialogProductId}
          addProduct={addProduct}
          setFocusIndex={setFocusIndex}
          onRowKeyDown={onRowKeyDown}
          setNewProductId={setNewProductId}
          setExpandedId={setExpandedId}
          rememberUndo={rememberUndo}
        />
      )}

      <ProductsFooterBar
        orderedCount={ordered.length}
        notice={notice}
        historyTop={historyTop}
        undoNotice={undoNotice}
        dismissNotice={() => setNotice(null)}
        generateOpen={generateOpen}
        setGenerateOpen={setGenerateOpen}
        generateHint={generateHint}
        selectedIds={selectedIds}
        selectedCount={selectedCount}
        setSelected={setSelected}
        rememberUndo={rememberUndo}
        exportOpen={exportOpen}
        setExportOpen={setExportOpen}
        exportButtonRef={exportButtonRef}
        setNotice={setNotice}
        adjustOpen={adjustOpen}
        setAdjustOpen={setAdjustOpen}
        adjustButtonRef={adjustButtonRef}
        deleteFromBar={deleteFromBar}
        clearSelectionFromBar={clearSelectionFromBar}
      />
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
