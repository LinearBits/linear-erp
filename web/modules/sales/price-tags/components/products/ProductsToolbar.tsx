import { useRef, type JSX, type RefObject } from 'react';
import {
  ArrowUpDownIcon,
  DownloadIcon,
  ImagePlusIcon,
  LayoutGridIcon,
  ListIcon,
  PackageIcon,
  PlusIcon,
  Rows3Icon,
  SearchIcon,
  UploadIcon,
  XIcon,
  type LucideIcon,
} from 'lucide-react';
import { useSlashFocus } from '@erp/components/pageKeys';
import { tooltipProps } from '../app/useTooltip';
import { PHOTO_ACCEPT } from '../design/designPanelModel';
import {
  isProductSort,
  PRODUCT_SORTS,
  type ProductSort,
  type ProductViewMode,
} from './productList';

const VIEW_MODES: ReadonlyArray<{
  mode: ProductViewMode;
  label: string;
  tip: string;
  icon: LucideIcon;
}> = [
  { mode: 'list', label: 'List view', tip: 'List view', icon: ListIcon },
  { mode: 'grid', label: 'Grid view', tip: 'Grid view — product cards', icon: LayoutGridIcon },
  { mode: 'compact', label: 'Compact view', tip: 'Compact dense view', icon: Rows3Icon },
];

/** The panel title and its icon actions: add, import, Catalog, photos, export. */
export function ProductsHeader({
  hasProducts,
  exportOpen,
  exportButtonRef,
  addShortcut = false,
  onAdd,
  onImport,
  onImportCatalog,
  onMatchPhotos,
  onToggleExport,
}: {
  hasProducts: boolean;
  exportOpen: boolean;
  exportButtonRef: RefObject<HTMLButtonElement | null>;
  /** "n" adds a product on this screen. */
  addShortcut?: boolean | undefined;
  onAdd(): void;
  onImport(): void;
  /** Null when the workspace has no Catalog to import from. */
  onImportCatalog: (() => void) | null;
  onMatchPhotos(files: File[]): void;
  onToggleExport(): void;
}): JSX.Element {
  const photoInputRef = useRef<HTMLInputElement>(null);
  return (
    <div className="panel__header">
      <h2 className="panel__title">Products</h2>
      <div className="products-panel__actions" data-print="hide">
        <button
          type="button"
          className="products-panel__icon-button"
          aria-label="Add product"
          tabIndex={0}
          {...tooltipProps('Add product', addShortcut ? 'n' : undefined)}
          onClick={onAdd}
        >
          <PlusIcon size={15} aria-hidden="true" />
        </button>
        <button
          type="button"
          className="products-panel__icon-button"
          aria-label="Import CSV"
          tabIndex={0}
          {...tooltipProps('Import CSV')}
          onClick={onImport}
        >
          <UploadIcon size={15} aria-hidden="true" />
        </button>
        {onImportCatalog ? (
          <button
            type="button"
            className="products-panel__icon-button"
            aria-label="Import from Catalog"
            tabIndex={0}
            {...tooltipProps('Import from Catalog')}
            onClick={onImportCatalog}
          >
            <PackageIcon size={15} aria-hidden="true" />
          </button>
        ) : null}
        <button
          type="button"
          className="products-panel__icon-button"
          aria-label="Match photos…"
          tabIndex={!hasProducts ? -1 : 0}
          {...tooltipProps(
            hasProducts ? 'Match photos by barcode, SKU or name…' : 'Add products first',
          )}
          disabled={!hasProducts}
          onClick={() => photoInputRef.current?.click()}
        >
          <ImagePlusIcon size={15} aria-hidden="true" />
        </button>
        <input
          ref={photoInputRef}
          type="file"
          accept={PHOTO_ACCEPT}
          multiple
          hidden
          onChange={(event) => {
            onMatchPhotos([...(event.target.files ?? [])]);
            event.target.value = '';
          }}
        />
        <button
          ref={exportButtonRef}
          type="button"
          className="products-panel__icon-button"
          aria-label="Export products…"
          aria-expanded={exportOpen}
          tabIndex={!hasProducts ? -1 : 0}
          {...tooltipProps('Export products as CSV, Excel or JSON…')}
          disabled={!hasProducts}
          onClick={onToggleExport}
        >
          <DownloadIcon size={15} aria-hidden="true" />
        </button>
      </div>
    </div>
  );
}

function SlashFocus({ input }: { input: RefObject<HTMLInputElement | null> }): null {
  useSlashFocus(input);
  return null;
}

/**
 * The search and the list bar under it: select all shown, the result count,
 * the view modes and the sort. `slashFocus` binds "/" to the search, for the
 * Products page where the list is the screen's main content.
 */
export function ProductsListControls({
  listId,
  searchRef,
  search,
  slashFocus,
  onSearchChange,
  onClearSearch,
  onFocusFirst,
  onOpenOnlyMatch,
  selectAllRef,
  allShownSelected,
  canSelect,
  onToggleAll,
  summary,
  viewMode,
  onViewModeChange,
  sort,
  onSortChange,
}: {
  listId: string;
  searchRef: RefObject<HTMLInputElement | null>;
  search: string;
  slashFocus: boolean;
  onSearchChange(search: string): void;
  onClearSearch(): void;
  onFocusFirst(): void;
  /** Opens the single listed product; false when more than one is listed. */
  onOpenOnlyMatch(): boolean;
  selectAllRef: RefObject<HTMLInputElement | null>;
  allShownSelected: boolean;
  canSelect: boolean;
  onToggleAll(): void;
  summary: string;
  viewMode: ProductViewMode;
  onViewModeChange(mode: ProductViewMode): void;
  sort: ProductSort;
  onSortChange(sort: ProductSort): void;
}): JSX.Element {
  return (
    <>
      {slashFocus ? <SlashFocus input={searchRef} /> : null}
      <div className="products-panel__search">
        <SearchIcon className="products-panel__search-icon" size={14} aria-hidden="true" />
        <input
          ref={searchRef}
          type="search"
          placeholder="Search name, SKU, barcode…"
          aria-label="Search products"
          title="Combine words across fields, use sku:CODE for an exact SKU, or add missing:sku, missing:barcode or missing:translation."
          aria-controls={listId}
          aria-keyshortcuts={slashFocus ? '/' : undefined}
          value={search}
          onChange={(event) => onSearchChange(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Escape' && search !== '') {
              event.preventDefault();
              event.stopPropagation();
              onSearchChange('');
            }
            if (event.key === 'ArrowDown') {
              event.preventDefault();
              onFocusFirst();
            }
            if (event.key === 'Enter' && onOpenOnlyMatch()) {
              event.preventDefault();
            }
          }}
        />
        {search !== '' ? (
          <button
            type="button"
            className="products-panel__search-clear"
            aria-label="Clear search"
            tabIndex={0}
            {...tooltipProps('Clear search', 'esc')}
            onClick={onClearSearch}
          >
            <XIcon size={13} aria-hidden="true" />
          </button>
        ) : slashFocus ? (
          <kbd className="products-panel__search-kbd" aria-hidden="true">
            /
          </kbd>
        ) : null}
      </div>
      <div className="products-panel__listbar">
        <input
          ref={selectAllRef}
          type="checkbox"
          className="products-panel__select-all"
          checked={allShownSelected}
          disabled={!canSelect}
          aria-label={
            allShownSelected ? 'Deselect all shown products' : 'Select all shown products'
          }
          {...(allShownSelected
            ? tooltipProps('Deselect all')
            : tooltipProps('Select all shown', 'mod+a'))}
          onChange={onToggleAll}
        />
        <span className="products-panel__result" role="status" aria-live="polite">
          {summary}
        </span>
        <div
          className="products-panel__view-modes"
          role="group"
          aria-label="Display mode"
          data-print="hide"
        >
          {VIEW_MODES.map(({ mode, label, tip, icon: Icon }) => (
            <button
              key={mode}
              type="button"
              className={`products-panel__view-btn${viewMode === mode ? ' is-active' : ''}`}
              aria-label={label}
              aria-pressed={viewMode === mode}
              tabIndex={0}
              {...tooltipProps(tip)}
              onClick={() => onViewModeChange(mode)}
            >
              <Icon size={12} aria-hidden="true" />
            </button>
          ))}
        </div>
        <label className="products-panel__sort">
          <ArrowUpDownIcon size={12} aria-hidden="true" />
          <span className="lp-sr-only">Sort products</span>
          <select
            value={sort}
            onChange={(event) => {
              if (isProductSort(event.target.value)) onSortChange(event.target.value);
            }}
          >
            {PRODUCT_SORTS.map((option) => (
              <option key={option.id} value={option.id}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
      </div>
    </>
  );
}
