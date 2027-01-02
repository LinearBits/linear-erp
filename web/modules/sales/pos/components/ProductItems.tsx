import { useState } from 'react';
import { InfoIcon, StarIcon } from 'lucide-react';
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
  trackInventory = true,
  stockChecked = false,
}: {
  readonly stock: number | undefined;
  readonly unit?: string | undefined;
  readonly trackInventory?: boolean | undefined;
  readonly stockChecked?: boolean | undefined;
}) {
  if (trackInventory === false) {
    return (
      <span
        className={cn(
          'inline-flex max-w-full items-center gap-1 rounded-full border border-good/25 bg-goodbg/75 px-1.5 py-0.5 text-[12px] leading-tight font-medium whitespace-nowrap text-good shadow-2xs',
        )}
      >
        <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-good" />
        In stock
      </span>
    );
  }
  const effective =
    stock !== undefined && Number.isFinite(stock) ? stock : stockChecked ? 0 : undefined;
  if (effective === undefined) return null;
  const isOut = effective <= 0;
  const isLow = effective > 0 && effective <= 5;
  const toneCls = isOut
    ? 'border-bad/30 bg-badbg/80 text-bad'
    : isLow
      ? 'border-warn/30 bg-warnbg/80 text-warn'
      : 'border-good/30 bg-goodbg/80 text-good';
  const dotCls = isOut ? 'bg-bad' : isLow ? 'bg-warn' : 'bg-good';
  return (
    <span
      className={cn(
        'inline-flex max-w-full items-center gap-1 rounded-full border px-1.5 py-0.5 text-[12px] leading-tight font-semibold whitespace-nowrap tabular-nums shadow-2xs',
        toneCls,
      )}
    >
      <span aria-hidden="true" className={cn('size-1.5 shrink-0 rounded-full', dotCls)} />
      {isOut
        ? 'Out of stock'
        : isLow
          ? `Low · ${formatQuantity(effective)}${unit ? ` ${unit}` : ''}`
          : `In stock · ${formatQuantity(effective)}${unit ? ` ${unit}` : ''}`}
    </span>
  );
}

export function ResultButton({
  title,
  detail,
  price,
  unit,
  stock,
  trackInventory = true,
  stockChecked = false,
  inCart,
  variantCount,
  hasVariants,
  pinned = false,
  onTogglePin,
  onInspect,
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
  readonly trackInventory?: boolean | undefined;
  readonly stockChecked?: boolean | undefined;
  readonly inCart?: string | undefined;
  readonly variantCount?: number | undefined;
  readonly hasVariants?: boolean | undefined;
  readonly pinned?: boolean | undefined;
  readonly onTogglePin?: (() => void) | undefined;
  readonly onInspect?: (() => void) | undefined;
  readonly quickKey?: number | null;
  readonly reserveQuickKey?: boolean | undefined;
  readonly framed?: boolean | undefined;
  readonly onClick: () => void;
  readonly disabled?: boolean;
}) {
  const variantText =
    variantCount && variantCount > 0
      ? countOf(variantCount, 'option')
      : hasVariants
        ? 'Options'
        : '';
  const meta = [detail, variantText].filter(Boolean).join(' · ');
  const actionPadding = onTogglePin && onInspect ? 'pe-16' : onTogglePin || onInspect ? 'pe-9' : '';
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
            ? 'pos-elev-1 border border-edge bg-panel enabled:hover:border-[var(--eh-line)] enabled:hover:bg-panel2/50'
            : inCart
              ? 'bg-[var(--eh-soft)] shadow-[inset_3px_0_var(--accent)] rtl:shadow-[inset_-3px_0_var(--accent)]'
              : '',
          actionPadding,
        )}
      >
        <span className="min-w-0 flex-[1_1_9rem]">
          <span
            className={cn(
              chromeText.sm,
              'line-clamp-1 font-medium [overflow-wrap:anywhere] text-ink',
            )}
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
              'min-w-5 shrink-0 rounded-full bg-primary-solid px-1.5 py-0.5 text-center leading-none font-semibold tabular-nums text-primary-solid-foreground shadow-2xs',
            )}
          >
            <span className="sr-only">In the order: </span>
            {inCart}
          </span>
        )}
        <StockBadge
          stock={stock}
          unit={unit}
          trackInventory={trackInventory}
          stockChecked={stockChecked}
        />
        <span
          className={cn(
            chromeText.sm,
            'pos-money--price ms-auto min-w-0 max-w-full text-end font-semibold tabular-nums [overflow-wrap:anywhere]',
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
      {(onInspect || onTogglePin) && (
        <span className="absolute end-1.5 flex items-center gap-0.5">
          {onInspect && (
            <button
              type="button"
              tabIndex={0}
              title={`Details & quick edit for ${title}`}
              aria-label="Product details"
              onClick={(e) => {
                e.stopPropagation();
                onInspect();
              }}
              className={cn(
                focusRing,
                'grid size-7 place-items-center rounded border border-transparent text-ink3 transition-colors hover:border-edge hover:bg-panel hover:text-ink',
              )}
            >
              <InfoIcon className="size-3.5" aria-hidden="true" />
            </button>
          )}
          {onTogglePin && (
            <button
              type="button"
              tabIndex={0}
              aria-label={pinned ? `Unpin ${title}` : `Pin ${title} to favorites`}
              aria-pressed={pinned}
              onClick={(e) => {
                e.stopPropagation();
                onTogglePin();
              }}
              className={cn(
                focusRing,
                'grid size-7 place-items-center rounded transition-opacity',
                pinned
                  ? 'text-warn opacity-100'
                  : 'text-ink3 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 hover:text-ink',
              )}
            >
              <StarIcon className={cn('size-3.5', pinned && 'fill-current')} aria-hidden="true" />
            </button>
          )}
        </span>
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
  stockChecked = false,
  inCart,
  variantCount,
  hasVariants: hasVariantsHint,
  pinned = false,
  onTogglePin,
  onInspect,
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
  readonly stockChecked?: boolean | undefined;
  readonly inCart?: string | undefined;
  readonly variantCount?: number | undefined;
  readonly hasVariants?: boolean | undefined;
  readonly pinned?: boolean | undefined;
  readonly onTogglePin?: (() => void) | undefined;
  readonly onInspect?: (() => void) | undefined;
  readonly compact?: boolean | undefined;
  readonly quickKey: number | null;
  readonly busy: boolean;
  readonly disabled: boolean;
  readonly onClick: () => void;
}) {
  const name = pickRecordLabel(product);
  const sku = typeof product['sku'] === 'string' ? product['sku'].trim() : '';
  const image = typeof product['image_url'] === 'string' ? product['image_url'].trim() : '';
  const trackInventory = product['track_inventory'] !== false;
  const effectiveStock =
    stock !== undefined && Number.isFinite(stock) ? stock : stockChecked ? 0 : undefined;
  const out = trackInventory && effectiveStock !== undefined && effectiveStock <= 0;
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
          'pos-tile relative flex h-full w-full min-w-0 touch-manipulation flex-col overflow-hidden rounded-[var(--radius)] border bg-panel text-start active:bg-[var(--eh-soft)] disabled:opacity-60',
          inCart
            ? 'border-[var(--eh-line)] ring-1 ring-accent/30'
            : 'border-edge enabled:hover:border-[var(--eh-line)]',
        )}
      >
        <span
          className={cn(
            'relative block w-full overflow-hidden border-b border-edge/60 bg-panel2',
            compact ? 'aspect-[16/9]' : 'aspect-[4/3]',
            out && 'opacity-65',
          )}
        >
          <ProductPhoto name={name} image={image} compact={compact} />
          {hasVariants && (
            <span
              className={cn(
                chromeText.xs,
                'absolute start-1.5 bottom-1.5 rounded bg-black/75 px-1.5 py-0.5 leading-none font-medium text-white backdrop-blur-[2px] shadow-2xs',
              )}
            >
              {variantLabel}
            </span>
          )}
          {quickKey && !inCart && (
            <kbd className="absolute end-1.5 bottom-1.5 hidden rounded bg-black/60 px-1 font-mono text-xs leading-tight text-white/95 sm:inline-block">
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
            compact ? 'gap-1 p-2' : 'gap-1.5 p-2.5',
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
          <span className="mt-auto flex w-full min-w-0 flex-col gap-1 pt-0.5">
            <span
              className={cn(
                compact ? chromeText.xs : chromeText.sm,
                'pos-money--price min-w-0 font-bold tabular-nums [overflow-wrap:anywhere]',
              )}
            >
              {busy ? 'Loading…' : price}
              {unit && !busy && <span className="font-normal text-ink3">/{unit}</span>}
            </span>
            <span className="flex items-center justify-between gap-1">
              <StockBadge
                stock={stock}
                unit={unit}
                trackInventory={trackInventory}
                stockChecked={stockChecked}
              />
            </span>
          </span>
        </span>
      </button>
      <span className="absolute start-1.5 top-1.5 flex items-center gap-1">
        {onTogglePin && (
          <button
            type="button"
            tabIndex={0}
            aria-label={pinned ? `Unpin ${name}` : `Pin ${name} to favorites`}
            aria-pressed={pinned}
            onClick={(e) => {
              e.stopPropagation();
              onTogglePin();
            }}
            className={cn(
              focusRing,
              'grid size-6 place-items-center rounded-full border border-black/15 bg-panel/90 shadow-xs backdrop-blur-[2px] transition-opacity',
              pinned
                ? 'text-warn opacity-100'
                : 'text-ink3 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 hover:text-ink',
            )}
          >
            <StarIcon className={cn('size-3', pinned && 'fill-current')} aria-hidden="true" />
          </button>
        )}
        {onInspect && (
          <button
            type="button"
            tabIndex={0}
            title={`Details & quick edit for ${name}`}
            aria-label="Product details"
            onClick={(e) => {
              e.stopPropagation();
              onInspect();
            }}
            className={cn(
              focusRing,
              'grid size-6 place-items-center rounded-full border border-edge bg-panel/92 text-ink2 shadow-xs backdrop-blur-[2px] transition-[opacity,color,background-color,border-color] opacity-85 group-hover:opacity-100 focus-visible:opacity-100 hover:border-[var(--eh-line)] hover:bg-panel hover:text-[var(--eh-ink)]',
            )}
          >
            <InfoIcon className="size-3" aria-hidden="true" />
          </button>
        )}
      </span>
    </li>
  );
}
