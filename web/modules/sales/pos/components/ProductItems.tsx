import { useState } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { monogram } from '@erp/kit/supplyStock';

function QuickKey({ value, className }: { readonly value: number; readonly className?: string }) {
  return (
    <kbd
      className={cn(
        'rounded border border-edge bg-panel2 px-1 font-mono text-[0.6rem] text-ink3',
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
  quickKey = null,
  framed = false,
  onClick,
  disabled,
}: {
  readonly title: string;
  readonly detail: string;
  readonly price: string;
  readonly unit?: string | undefined;
  readonly stock?: number | undefined;
  readonly quickKey?: number | null;
  /** Draws a border: for buttons laid out side by side instead of in a list. */
  readonly framed?: boolean | undefined;
  readonly onClick: () => void;
  readonly disabled?: boolean;
}) {
  return (
    <li>
      <button
        tabIndex={disabled ? -1 : 0}
        type="button"
        title={[title, detail].filter(Boolean).join(' · ')}
        disabled={disabled}
        onClick={onClick}
        aria-keyshortcuts={quickKey ? `Alt+${quickKey}` : undefined}
        className={cn(
          focusRing,
          'flex min-h-11 w-full flex-wrap items-center gap-x-2 gap-y-1 rounded-md px-2 py-2 text-start hover:bg-panel2 disabled:opacity-60',
          framed && 'border border-edge bg-panel hover:border-[var(--eh-ink)]',
        )}
      >
        <span className="min-w-0 flex-[1_1_9rem]">
          <span className={cn(chromeText.sm, 'line-clamp-2 [overflow-wrap:anywhere] text-ink')}>
            <bdi>{title}</bdi>
          </span>
          {detail && (
            <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{detail}</span>
          )}
        </span>
        <StockBadge stock={stock} unit={unit} />
        <span
          className={cn(
            chromeText.sm,
            'ms-auto min-w-0 max-w-full text-end font-medium tabular-nums [overflow-wrap:anywhere] text-ink2',
          )}
        >
          {price}
          {unit && <span className="font-normal text-ink3">/{unit}</span>}
        </span>
        {quickKey && <QuickKey value={quickKey} className="self-center" />}
      </button>
    </li>
  );
}

/** A product's photo, or its initials when it has none or the photo does not load. */
function ProductPhoto({ name, image }: { readonly name: string; readonly image: string }) {
  const [failed, setFailed] = useState('');
  if (image && failed !== image) {
    return (
      <img
        src={image}
        alt=""
        loading="lazy"
        decoding="async"
        draggable={false}
        onError={() => setFailed(image)}
        className="size-full object-cover"
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className="grid size-full place-items-center bg-panel2 text-2xl font-semibold text-ink3"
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
  readonly quickKey: number | null;
  readonly busy: boolean;
  readonly disabled: boolean;
  readonly onClick: () => void;
}) {
  const name = pickRecordLabel(product);
  const sku = typeof product['sku'] === 'string' ? product['sku'].trim() : '';
  const image = typeof product['image_url'] === 'string' ? product['image_url'].trim() : '';
  const out = stock !== undefined && stock <= 0;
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
          'relative flex h-full w-full min-w-0 touch-manipulation flex-col overflow-hidden rounded-[var(--radius)] border bg-panel text-start transition-colors hover:border-[var(--eh-ink)] active:bg-[var(--eh-soft)] disabled:opacity-60 motion-reduce:transition-none',
          inCart ? 'border-[var(--eh-ink)]' : 'border-edge',
        )}
      >
        <span
          className={cn('block aspect-[4/3] w-full overflow-hidden bg-panel2', out && 'opacity-50')}
        >
          <ProductPhoto name={name} image={image} />
        </span>
        {inCart && (
          <span
            className={cn(
              chromeText.xs,
              'absolute end-1.5 top-1.5 min-w-6 rounded-full bg-primary-solid px-1.5 py-0.5 text-center font-semibold text-primary-solid-foreground',
            )}
          >
            <span className="sr-only">In the order: </span>
            {inCart}
          </span>
        )}
        <span className="flex w-full min-w-0 flex-1 flex-col gap-1 p-2">
          <span
            className={cn(
              chromeText.sm,
              'line-clamp-2 w-full font-medium [overflow-wrap:anywhere] text-ink',
            )}
          >
            <bdi>{name}</bdi>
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
