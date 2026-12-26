import type { JSX, KeyboardEvent, RefObject } from 'react';
import { SearchXIcon } from 'lucide-react';
import type { Product, ProjectSettings } from '../../lib/types';
import { productCopy, productFigures, type ProductViewMode } from './productList';
import { ProductEditForm } from './ProductEditForm';
import { ProductCard, ProductCompactRow, ProductRow } from './ProductListViews';

export function ProductsResultsView({
  baseId,
  listHintId,
  viewMode,
  listedSearch,
  matchingCount,
  visible,
  products,
  settings,
  tagCounts,
  selected,
  expandedId,
  newProductId,
  matchIds,
  activeIndex,
  rowRefs,
  clearSearch,
  toggleRowSelection,
  setDialogProductId,
  addProduct,
  setFocusIndex,
  onRowKeyDown,
  setNewProductId,
  setExpandedId,
  rememberUndo,
}: {
  baseId: string;
  listHintId: string;
  viewMode: ProductViewMode;
  listedSearch: string;
  matchingCount: number;
  visible: readonly Product[];
  products: Record<string, Product>;
  settings: ProjectSettings;
  tagCounts: ReadonlyMap<string, number>;
  selected: ReadonlySet<string>;
  expandedId: string | null;
  newProductId: string | null;
  matchIds: ReadonlySet<string>;
  activeIndex: number;
  rowRefs: RefObject<Map<string, HTMLButtonElement>>;
  clearSearch(): void;
  toggleRowSelection(id: string, extend: boolean): void;
  setDialogProductId(id: string | null): void;
  addProduct(product: Omit<Product, 'id'>): string;
  setFocusIndex(index: number): void;
  onRowKeyDown(event: KeyboardEvent<HTMLButtonElement>, index: number, product: Product): void;
  setNewProductId(id: string | null): void;
  setExpandedId(id: string | null): void;
  rememberUndo(text: string): void;
}): JSX.Element {
  return (
    <div
      id={`${baseId}-list`}
      className="products-panel__list"
      role="list"
      aria-label="Products"
      aria-describedby={listHintId}
    >
      <p id={listHintId} className="lp-sr-only">
        Use the up and down arrow keys to move between products, Enter to edit, X to select, Delete
        to remove the selected products, and plus or minus to change print copies.
      </p>
      {matchingCount === 0 && (
        <div className="products-panel__no-results" role="status">
          <span className="products-panel__empty-icon" aria-hidden="true">
            <SearchXIcon size={20} />
          </span>
          <strong>No matches for “{listedSearch.trim()}”</strong>
          <p>Try a product name, SKU, barcode or category.</p>
          <button tabIndex={0} type="button" className="button button--small" onClick={clearSearch}>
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
    </div>
  );
}
