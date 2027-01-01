import { useState } from 'react';
import { StarIcon } from 'lucide-react';
import { hueForName } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatQuantity } from '@erp/kit/format';
import { monogram } from '@erp/kit/supplyStock';

function QuickKey({ value, className }: { readonly value: number; readonly className?: string }) {
  return (
    <kbd
      className={cn(
        'inline-flex min-w-5 items-center justify-center rounded border border-edge bg-panel2 px-1 font-mono text-xs leading-snug text-ink3',
        className,
      )}
    >
      {value}
    </kbd>
  );
}

function StockBadge({
  stock,
  unit,
}: {
  readonly stock: number | undefined;
  readonly unit?: string | undefined;
}) {
  if (stock === undefined || !Number.isFinite(stock)) return null;
  const tone = stock <= 0 ? 'text-bad' : stock <= 5 ? 'text-warn' : 'text-ink3';
  return (
    <span className={cn(chromeText.xs, 'min-w-0 [overflow-wrap:anywhere] tabular-nums', tone)}>
      {stock <= 0 ? 'Out of stock' : `${formatQuantity(stock)}${unit ? ` ${unit}` : ''} left`}
    </span>
  );
}

export function ResultButton({
  title,
  detail,
  price,
  unit,
  stock,
  inCart,
  variantCount,
  hasVariants,
  pinned = false,
  onTogglePin,
  quickKey = null,
  reserveQuickKey = false,
  framed = false,
  onClick,
  disabled,
}: {
  readonly title: string;
  readonly detail: string;
  readonly price: string;
  readonly unit?: string | undefined;
  readonly stock?: number | undefined;
  readonly inCart?: string | undefined;
  readonly variantCount?: number | undefined;
  readonly hasVariants?: boolean | undefined;
  readonly pinned?: boolean | undefined;
  readonly onTogglePin?: (() => void) | undefined;
  readonly quickKey?: number | null;
  readonly reserveQuickKey?: boolean | undefined;
  readonly framed?: boolean | undefined;
  readonly onClick: () => void;
  readonly disabled?: boolean;
}) {
  const variantText =
    variantCount && variantCount > 0 ? countOf(variantCount, 'option') : hasVariants ? 'Options' : '';
  const meta = [detail, variantText].filter(Boolean).join(' · ');
  return (
    <li className="group relative flex items-center">
      <button
        tabIndex={disabled ? -1 : 0}
        type="button"
        title={[title, meta].filter(Boolean).join(' · ')}
        disabled={disabled}
        onClick={onClick}
        aria-keyshortcuts={quickKey ? `Alt+${quickKey}` : undefined}
        className={cn(
          focusRing,
          'flex min-h-10 w-full flex-wrap items-center gap-x-2.5 gap-y-0.5 rounded-[var(--radius)] px-2.5 py-1.5 text-start transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:hover:bg-panel2/70 enabled:active:scale-[0.995] disabled:opacity-60 motion-reduce:transition-none',
          framed
            ? 'border border-edge bg-panel enabled:hover:border-[var(--eh-line)] enabled:hover:bg-panel2/50'
            : inCart
              ? 'bg-[var(--eh-soft)] shadow-[inset_3px_0_var(--accent)] rtl:shadow-[inset_-3px_0_var(--accent)]'
              : '',
          onTogglePin && 'pe-9',
        )}
      >
        <span className="min-w-0 flex-[1_1_9rem]">
          <span
            className={cn(chromeText.sm, 'line-clamp-1 font-medium [overflow-wrap:anywhere] text-ink')}
          >
            <bdi dir="auto">{title}</bdi>
          </span>
          {meta && (
            <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
              <bdi dir="auto">{meta}</bdi>
            </span>
          )}
        </span>
        {inCart && (
          <span
            className={cn(
              chromeText.xs,
              'min-w-5 shrink-0 rounded-full bg-primary-solid px-1.5 py-0.5 text-center leading-none font-semibold tabular-nums text-primary-solid-foreground',
            )}
          >
            <span className="sr-only">In the order: </span>
            {inCart}
          </span>
        )}
        <StockBadge stock={stock} unit={unit} />
        <span
          className={cn(
            chromeText.sm,
            'ms-auto min-w-0 max-w-full text-end font-semibold tabular-nums [overflow-wrap:anywhere] text-ink',
          )}
        >
          {price}
          {unit && <span className="font-normal text-ink3">/{unit}</span>}
        </span>
        {(reserveQuickKey || quickKey) && (
          <span className="flex w-5 shrink-0 justify-end">
            {quickKey ? <QuickKey value={quickKey} /> : null}
          </span>
        )}
      </button>
      {onTogglePin && (
        <button
          type="button"
          tabIndex={0}
          aria-label={pinned ? `Unpin ${title}` : `Pin ${title} to favorites`}
          aria-pressed={pinned}
          onClick={onTogglePin}
          className={cn(
            focusRing,
            'absolute end-1.5 grid size-7 place-items-center rounded transition-opacity',
            pinned
              ? 'text-warn opacity-100'
              : 'text-ink3 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 hover:text-ink',
          )}
        >
          <StarIcon className={cn('size-3.5', pinned && 'fill-current')} aria-hidden="true" />
        </button>
      )}
    </li>
  );
}

/** A product's photo, or its softly tinted initials when it has none or the photo does not load. */
function ProductPhoto({
  name,
  image,
  compact = false,
}: {
  readonly name: string;
  readonly image: string;
  readonly compact?: boolean | undefined;
}) {
  const [failed, setFailed] = useState('');
  const safeImage = /^(?:https?:\/\/|\/|data:image\/)/i.test(image) ? image : '';
  if (safeImage && failed !== safeImage) {
    return (
      <span className="relative block size-full bg-white">
        <img
          src={safeImage}
          alt=""
          loading="lazy"
          decoding="async"
          draggable={false}
          onError={() => setFailed(safeImage)}
          className="size-full object-cover"
        />
        <span
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 shadow-[inset_0_0_0_1px_rgba(0,0,0,0.08)]"
        />
      </span>
    );
  }
  return (
    <span
      aria-hidden="true"
      data-erp-hue={hueForName(name)}
      className={cn(
        'grid size-full place-items-center bg-[var(--eh-soft)] font-semibold tracking-tight text-[var(--eh-ink)]',
        compact ? 'text-lg' : 'text-2xl',
      )}
    >
      {monogram(name)}
    </span>
  );
}

export function ProductTile({
  product,
  price,
  unit,
  stock,
  inCart,
  variantCount,
  hasVariants: hasVariantsHint,
  pinned = false,
  onTogglePin,
  compact = false,
  quickKey,
  busy,
  disabled,
  onClick,
}: {
  readonly product: ErpRecord;
  readonly price: string;
  readonly unit?: string | undefined;
  readonly stock?: number | undefined;
  readonly inCart?: string | undefined;
  readonly variantCount?: number | undefined;
  readonly hasVariants?: boolean | undefined;
  readonly pinned?: boolean | undefined;
  readonly onTogglePin?: (() => void) | undefined;
  readonly compact?: boolean | undefined;
  readonly quickKey: number | null;
  readonly busy: boolean;
  readonly disabled: boolean;
  readonly onClick: () => void;
}) {
  const name = pickRecordLabel(product);
  const sku = typeof product['sku'] === 'string' ? product['sku'].trim() : '';
  const image = typeof product['image_url'] === 'string' ? product['image_url'].trim() : '';
  const out = stock !== undefined && stock <= 0;
  const hasVariants = (variantCount !== undefined && variantCount > 0) || hasVariantsHint === true;
  const variantLabel =
    variantCount !== undefined && variantCount > 0 ? countOf(variantCount, 'option') : 'Options';
  return (
    <li className="group relative min-w-0">
      <button
        tabIndex={disabled ? -1 : 0}
        type="button"
        disabled={disabled}
        onClick={onClick}
        title={[name, sku !== name ? sku : '', quickKey ? `Alt+${quickKey}` : '']
          .filter(Boolean)
          .join(' · ')}
        aria-keyshortcuts={quickKey ? `Alt+${quickKey}` : undefined}
        className={cn(
          focusRing,
          'relative flex h-full w-full min-w-0 touch-manipulation flex-col overflow-hidden rounded-[var(--radius)] border bg-panel text-start transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:hover:border-[var(--eh-line)] enabled:active:scale-[0.985] active:bg-[var(--eh-soft)] disabled:opacity-60 motion-reduce:transition-none',
          inCart ? 'border-[var(--eh-line)] ring-1 ring-accent/25' : 'border-edge',
        )}
      >
        <span
          className={cn(
            'relative block w-full overflow-hidden border-b border-edge/60 bg-panel2',
            compact ? 'aspect-[16/9]' : 'aspect-[4/3]',
            out && 'opacity-50',
          )}
        >
          <ProductPhoto name={name} image={image} compact={compact} />
          {hasVariants && (
            <span
              className={cn(
                chromeText.xs,
                'absolute start-1.5 bottom-1.5 rounded bg-black/70 px-1.5 py-0.5 leading-none font-medium text-white backdrop-blur-[2px]',
              )}
            >
              {variantLabel}
            </span>
          )}
          {quickKey && !inCart && (
            <kbd className="absolute end-1.5 bottom-1.5 hidden rounded bg-black/55 px-1 font-mono text-xs leading-tight text-white/90 sm:inline-block">
              {quickKey}
            </kbd>
          )}
        </span>
        {inCart && (
          <span
            className={cn(
              chromeText.xs,
              'absolute end-1.5 top-1.5 min-w-5 rounded-full bg-primary-solid px-1.5 py-0.5 text-center leading-none font-semibold tabular-nums text-primary-solid-foreground shadow-sm ring-1 ring-black/20',
            )}
          >
            <span className="sr-only">In the order: </span>
            {inCart}
          </span>
        )}
        <span
          className={cn(
            'flex w-full min-w-0 flex-1 flex-col',
            compact ? 'gap-0.5 p-1.5' : 'gap-1 p-2',
          )}
        >
          <span
            className={cn(
              compact ? chromeText.xs : chromeText.sm,
              'line-clamp-2 w-full font-medium [overflow-wrap:anywhere] text-ink',
            )}
          >
            <bdi dir="auto">{name}</bdi>
          </span>
          <span className="mt-auto flex w-full min-w-0 flex-wrap items-baseline justify-between gap-x-1.5 pt-0.5">
            <span
              className={cn(
                compact ? chromeText.xs : chromeText.sm,
                'min-w-0 font-semibold tabular-nums [overflow-wrap:anywhere] text-ink',
              )}
            >
              {busy ? 'Loading…' : price}
              {unit && !busy && <span className="font-normal text-ink3">/{unit}</span>}
            </span>
            <StockBadge stock={stock} unit={unit} />
          </span>
        </span>
      </button>
      {onTogglePin && (
        <button
          type="button"
          tabIndex={0}
          aria-label={pinned ? `Unpin ${name}` : `Pin ${name} to favorites`}
          aria-pressed={pinned}
          onClick={onTogglePin}
          className={cn(
            focusRing,
            'absolute start-1.5 top-1.5 grid size-6 place-items-center rounded-full border border-black/10 bg-panel/90 backdrop-blur-[2px] transition-opacity',
            pinned
              ? 'text-warn opacity-100'
              : 'text-ink3 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 hover:text-ink',
          )}
        >
          <StarIcon className={cn('size-3', pinned && 'fill-current')} aria-hidden="true" />
        </button>
      )}
    </li>
  );
}
