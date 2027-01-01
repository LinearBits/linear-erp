import type { DragEvent, JSX, KeyboardEvent, MouseEvent, ReactNode } from 'react';
import { CopyIcon, Maximize2Icon, PrinterIcon, TagIcon } from 'lucide-react';
import { countLabel, plural } from '@/lib/utils/plural';
import type { Product, ProjectSettings } from '../../lib/types';
import { formatMoney } from '../../lib/pricing';
import { tooltipProps } from '../app/useTooltip';
import { productInitials, type ProductFigures } from './productList';

type MoneySettings = Pick<ProjectSettings, 'currency' | 'locale'>;

/** Lets a product be dropped on a label to bind it. */
function startProductDrag(event: DragEvent<HTMLElement>, id: string): void {
  event.dataTransfer.setData('application/x-pricetag-product-id', id);
  event.dataTransfer.effectAllowed = 'copy';
}

function ProductThumb({ product, className }: { product: Product; className: string }) {
  return (
    <span className={className} aria-hidden="true">
      {product.imageSrc ? <img src={product.imageSrc} alt="" /> : productInitials(product.name)}
    </span>
  );
}

function OpenDialogButton({
  product,
  className,
  size,
  onOpen,
}: {
  product: Product;
  className: string;
  size: number;
  onOpen(): void;
}) {
  return (
    <button
      type="button"
      className={className}
      aria-label={`Edit ${product.name || 'product'} in dialog`}
      tabIndex={0}
      {...tooltipProps('Edit in dialog…')}
      onClick={(event) => {
        event.stopPropagation();
        onOpen();
      }}
    >
      <Maximize2Icon size={size} />
    </button>
  );
}

interface ProductItemProps {
  product: Product;
  figures: ProductFigures;
  settings: MoneySettings;
  selected: boolean;
  onToggleSelect(extend: boolean): void;
  onOpenDialog(): void;
}

/** One product in the grid view: a card that opens the edit dialog. */
export function ProductCard({
  product,
  figures: { charged, discount, deal, tags },
  settings,
  selected,
  onToggleSelect,
  onOpenDialog,
  onDuplicate,
}: ProductItemProps & { onDuplicate(): void }): JSX.Element {
  const moneyOpts = { locale: settings.locale };
  return (
    <div
      role="listitem"
      draggable
      onDragStart={(event) => startProductDrag(event, product.id)}
      className={`product-card${selected ? ' is-selected' : ''}`}
      onClick={onOpenDialog}
    >
      <div className="product-card__header">
        <input
          type="checkbox"
          className="product-card__check"
          checked={selected}
          readOnly
          aria-label={`Select ${product.name || 'product'}`}
          onClick={(event) => {
            event.stopPropagation();
            onToggleSelect(event.shiftKey);
          }}
        />
        <ProductThumb product={product} className="product-card__thumb" />
        <OpenDialogButton
          product={product}
          className="product-card__dialog-btn"
          size={12}
          onOpen={onOpenDialog}
        />
      </div>
      <div className="product-card__body">
        <h4 className="product-card__name" title={product.name || undefined}>
          {product.name || 'Untitled product'}
        </h4>
        {product.nameAr ? (
          <p className="product-card__name-ar" dir="rtl" lang="ar" title={product.nameAr}>
            {product.nameAr}
          </p>
        ) : null}
        <div className="product-card__pricing">
          <span className="product-card__price">
            {formatMoney(charged, settings.currency, moneyOpts)}
          </span>
          {product.oldPrice !== undefined && (
            <span className="product-card__old-price">
              {formatMoney(product.oldPrice, settings.currency, moneyOpts)}
            </span>
          )}
          {discount !== null && (
            <span className="lp-chip lp-chip--red product-card__discount">-{discount}%</span>
          )}
        </div>
        {deal !== null && (
          <div className="product-card__deal">
            <span className="lp-chip lp-chip--violet deal-chip" title={deal}>
              {deal}
            </span>
          </div>
        )}
        <div className="product-card__meta">
          {product.category ? (
            <span className="product-card__cat">{product.category}</span>
          ) : product.sku ? (
            <span className="product-card__cat">{product.sku}</span>
          ) : null}
          {tags > 0 ? (
            <span className="product-card__tags">
              <TagIcon size={10} aria-hidden="true" />
              {tags}
            </span>
          ) : null}
          {product.copies !== undefined ? (
            <span className="lp-chip product-card__copies">
              <PrinterIcon size={10} aria-hidden="true" />×{product.copies}
            </span>
          ) : null}
        </div>
      </div>
      <div className="product-card__actions">
        <button
          tabIndex={0}
          type="button"
          className="button button--small"
          onClick={(event) => {
            event.stopPropagation();
            onOpenDialog();
          }}
        >
          Edit
        </button>
        <button
          type="button"
          className="button button--small"
          aria-label="Duplicate product"
          tabIndex={0}
          {...tooltipProps('Duplicate')}
          onClick={(event) => {
            event.stopPropagation();
            onDuplicate();
          }}
        >
          <CopyIcon size={12} />
        </button>
      </div>
    </div>
  );
}

/** One product in the compact view: a single dense line. */
export function ProductCompactRow({
  product,
  figures: { charged, discount, tags },
  settings,
  selected,
  onToggleSelect,
  onOpenDialog,
}: ProductItemProps): JSX.Element {
  return (
    <div
      role="listitem"
      draggable
      onDragStart={(event) => startProductDrag(event, product.id)}
      className={`product-compact-row${selected ? ' is-selected' : ''}`}
      onClick={onOpenDialog}
    >
      <input
        type="checkbox"
        className="product-compact-row__check"
        checked={selected}
        readOnly
        aria-label={`Select ${product.name || 'product'}`}
        onClick={(event) => {
          event.stopPropagation();
          onToggleSelect(event.shiftKey);
        }}
      />
      <ProductThumb product={product} className="product-compact-row__thumb" />
      <span className="product-compact-row__name" title={product.name || undefined}>
        {product.name || 'Untitled product'}
      </span>
      {product.nameAr ? (
        <span className="product-compact-row__name-ar" dir="rtl" lang="ar">
          {product.nameAr}
        </span>
      ) : null}
      <span className="product-compact-row__price">
        {formatMoney(charged, settings.currency, { locale: settings.locale })}
      </span>
      {discount !== null && (
        <span className="lp-chip lp-chip--red product-compact-row__discount">-{discount}%</span>
      )}
      {tags > 0 ? (
        <span className="product-compact-row__tags" title={`${tags} tags`}>
          <TagIcon size={10} aria-hidden="true" />
          {tags}
        </span>
      ) : null}
      <OpenDialogButton
        product={product}
        className="product-compact-row__dialog-btn"
        size={11}
        onOpen={onOpenDialog}
      />
    </div>
  );
}

/**
 * One product in the list view: a roving-focus summary row that expands into
 * the inline edit form (`children`).
 */
export function ProductRow({
  product,
  figures: { charged, discount, deal, tags },
  settings,
  selected,
  expanded,
  outsideSearch,
  search,
  tabbable,
  formId,
  rowRef,
  onFocus,
  onKeyDown,
  onSummaryClick,
  onToggleSelect,
  onOpenDialog,
  children,
}: ProductItemProps & {
  expanded: boolean;
  /** Open for editing although the search no longer matches it. */
  outsideSearch: boolean;
  search: string;
  tabbable: boolean;
  formId: string;
  rowRef(element: HTMLButtonElement | null): void;
  onFocus(): void;
  onKeyDown(event: KeyboardEvent<HTMLButtonElement>): void;
  onSummaryClick(event: MouseEvent<HTMLButtonElement>): void;
  children?: ReactNode;
}): JSX.Element {
  const moneyOpts = { locale: settings.locale };
  return (
    <div
      role="listitem"
      draggable={!expanded}
      onDragStart={(event) => startProductDrag(event, product.id)}
      className={`product-row${expanded ? ' is-expanded' : ''}${selected ? ' is-selected' : ''}${outsideSearch ? ' is-outside-search' : ''}`}
    >
      <div className="product-row__line">
        <input
          type="checkbox"
          className="product-row__check"
          tabIndex={-1}
          checked={selected}
          readOnly
          aria-label={`Select ${product.name || 'product'}`}
          {...tooltipProps('Select · Shift-click for a range', 'x')}
          onClick={(event) => onToggleSelect(event.shiftKey)}
        />
        <button
          ref={rowRef}
          type="button"
          className="product-row__summary"
          tabIndex={tabbable ? 0 : -1}
          aria-expanded={expanded}
          aria-controls={expanded ? formId : undefined}
          onFocus={onFocus}
          onKeyDown={onKeyDown}
          onClick={onSummaryClick}
        >
          <ProductThumb product={product} className="product-row__thumb" />
          <span className="product-row__body">
            <span className="product-row__top">
              <span className="product-row__name" title={product.name || undefined}>
                {product.name || 'Untitled product'}
              </span>
              <span
                className="product-row__price"
                title={
                  charged !== product.price
                    ? `Entered as ${formatMoney(product.price, settings.currency, moneyOpts)}; prints with the charm ending`
                    : undefined
                }
              >
                {formatMoney(charged, settings.currency, moneyOpts)}
              </span>
            </span>
            <span className="product-row__meta">
              <span className="product-row__secondary">
                {outsideSearch ? (
                  <span
                    className="lp-chip product-row__outside"
                    title={`Open for editing, but it doesn’t match “${search.trim()}”`}
                  >
                    Not a match
                  </span>
                ) : null}
                {tags > 0 ? (
                  <span className="product-row__tags" title={`On ${countLabel(tags, 'label')}`}>
                    <TagIcon size={10} aria-hidden="true" />
                    {tags}
                    <span className="lp-sr-only"> {plural(tags, 'label')}</span>
                  </span>
                ) : null}
                {product.copies !== undefined ? (
                  <span
                    className="lp-chip product-row__copies"
                    title={`Prints ${countLabel(product.copies, 'tag')}, replacing the default copies`}
                  >
                    <PrinterIcon size={10} aria-hidden="true" />
                    <span aria-hidden="true">×{product.copies}</span>
                    <span className="lp-sr-only">
                      {countLabel(product.copies, 'print copy', 'print copies')}
                    </span>
                  </span>
                ) : null}
                {product.nameAr ? (
                  <span className="product-row__name-ar" dir="rtl" lang="ar" title={product.nameAr}>
                    {product.nameAr}
                  </span>
                ) : (
                  <span className="product-row__category" title={product.category ?? product.sku}>
                    {product.category ?? product.sku ?? ''}
                  </span>
                )}
              </span>
              <span className="product-row__sub">
                {product.oldPrice !== undefined && (
                  <span className="product-row__old-price">
                    <span className="lp-sr-only">was </span>
                    {formatMoney(product.oldPrice, settings.currency, moneyOpts)}
                  </span>
                )}
                {discount !== null && <span className="lp-chip lp-chip--red">-{discount}%</span>}
              </span>
            </span>
            {deal !== null && (
              <span className="product-row__deal">
                <span className="lp-chip lp-chip--violet deal-chip" title={deal}>
                  {deal}
                </span>
              </span>
            )}
          </span>
        </button>
        <OpenDialogButton
          product={product}
          className="product-row__dialog-btn"
          size={12}
          onOpen={onOpenDialog}
        />
      </div>
      {children}
    </div>
  );
}
