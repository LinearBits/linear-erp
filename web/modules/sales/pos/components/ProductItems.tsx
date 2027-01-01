import { useState } from 'react';
import { hueForName } from '@linearbits/sdk';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatQuantity } from '@erp/kit/format';
import { monogram } from '@erp/kit/supplyStock';

function QuickKey({ value, className }: { readonly value: number; readonly className?: string }) {
  return (
    <kbd
      className={cn(
        'inline-flex min-w-5 items-center justify-center rounded border border-edge bg-panel2 px-1 font-mono text-[12px] leading-snug text-ink3',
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
  /** How much of it the order holds, as its line says it ("2", "250 g"). */
  readonly inCart?: string | undefined;
  /** Active variant count when known, so cashiers know tapping opens options. */
  readonly variantCount?: number | undefined;
  /** Shows an "Options" marker when variants exist but the page slice is capped. */
  readonly hasVariants?: boolean | undefined;
  readonly quickKey?: number | null;
  /** Keeps the shortcut column aligned across rows 1–9 and rows 10+. */
  readonly reserveQuickKey?: boolean | undefined;
  /** Draws a border: for buttons laid out side by side instead of in a list. */
  readonly framed?: boolean | undefined;
  readonly onClick: () => void;
  readonly disabled?: boolean;
}) {
  const variantText =
    variantCount && variantCount > 0 ? countOf(variantCount, 'option') : hasVariants ? 'Options' : '';
  const meta = [detail, variantText].filter(Boolean).join(' · ');
  return (
    <li>
      <button
        tabIndex={disabled ? -1 : 0}
        type="button"
        title={[title, meta].filter(Boolean).join(' · ')}
        disabled={disabled}
        onClick={onClick}
        aria-keyshortcuts={quickKey ? `Alt+${quickKey}` : undefined}
        className={cn(
          focusRing,
          'flex min-h-12 w-full flex-wrap items-center gap-x-3 gap-y-1 rounded-[var(--radius)] px-2.5 py-2 text-start transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:hover:bg-panel2/70 enabled:active:scale-[0.995] disabled:opacity-60 motion-reduce:transition-none',
          framed
            ? 'border border-edge bg-panel enabled:hover:border-[var(--eh-line)] enabled:hover:bg-panel2/50'
            : inCart
              ? 'bg-[var(--eh-soft)] shadow-[inset_3px_0_var(--accent)] rtl:shadow-[inset_-3px_0_var(--accent)]'
              : '',
        )}
      >
        <span className="min-w-0 flex-[1_1_9rem]">
          <span
            className={cn(chromeText.sm, 'line-clamp-2 font-medium [overflow-wrap:anywhere] text-ink')}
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
              'min-w-6 shrink-0 rounded-full bg-primary-solid px-1.5 py-0.5 text-center leading-none font-semibold tabular-nums text-primary-solid-foreground',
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
          <span className="flex w-6 shrink-0 justify-end">
            {quickKey ? <QuickKey value={quickKey} /> : null}
          </span>
        )}
      </button>
    </li>
  );
}

/** A product's photo, or its softly tinted initials when it has none or the photo does not load. */
function ProductPhoto({ name, image }: { readonly name: string; readonly image: string }) {
  const [failed, setFailed] = useState('');
  if (image && failed !== image) {
    return (
      <span className="relative block size-full bg-white">
        <img
          src={image}
          alt=""
          loading="lazy"
          decoding="async"
          draggable={false}
          onError={() => setFailed(image)}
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
      className="grid size-full place-items-center bg-[var(--eh-soft)] text-2xl font-semibold tracking-tight text-[var(--eh-ink)]"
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
  quickKey,
  busy,
  disabled,
  onClick,
}: {
  readonly product: ErpRecord;
  readonly price: string;
  /** What the price is per, for a product sold by weight or length ("kg"). */
  readonly unit?: string | undefined;
  readonly stock?: number | undefined;
  /** How much of it the order holds, as its line says it ("2", "250 g"). */
  readonly inCart?: string | undefined;
  /** Active variant count when known, so cashiers know tapping opens options. */
  readonly variantCount?: number | undefined;
  /** Shows an "Options" marker when variants exist but the page slice is capped. */
  readonly hasVariants?: boolean | undefined;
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
    <li className="min-w-0">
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
          'group relative flex h-full w-full min-w-0 touch-manipulation flex-col overflow-hidden rounded-[var(--radius)] border bg-panel text-start transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] enabled:hover:border-[var(--eh-line)] enabled:active:scale-[0.985] active:bg-[var(--eh-soft)] disabled:opacity-60 motion-reduce:transition-none',
          inCart ? 'border-[var(--eh-line)] ring-1 ring-accent/25' : 'border-edge',
        )}
      >
        <span
          className={cn(
            'relative block aspect-[4/3] w-full overflow-hidden border-b border-edge/60 bg-panel2',
            out && 'opacity-50',
          )}
        >
          <ProductPhoto name={name} image={image} />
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
        </span>
        {inCart && (
          <span
            className={cn(
              chromeText.xs,
              'absolute end-1.5 top-1.5 min-w-6 rounded-full bg-primary-solid px-1.5 py-0.5 text-center leading-none font-semibold tabular-nums text-primary-solid-foreground shadow-sm ring-1 ring-black/20',
            )}
          >
            <span className="sr-only">In the order: </span>
            {inCart}
          </span>
        )}
        <span className="flex w-full min-w-0 flex-1 flex-col gap-1 p-2.5">
          <span
            className={cn(
              chromeText.sm,
              'line-clamp-2 w-full font-medium [overflow-wrap:anywhere] text-ink',
            )}
          >
            <bdi dir="auto">{name}</bdi>
          </span>
          <span className="mt-auto flex w-full min-w-0 flex-wrap items-baseline justify-between gap-x-2">
            <span
              className={cn(
                chromeText.sm,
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
    </li>
  );
}
