import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { hueForName } from '@linearbits/sdk';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import { Monogram } from '@erp/components/CommerceBlocks';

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

function StockBadge({ stock }: { readonly stock: number | undefined }) {
  if (stock === undefined || !Number.isFinite(stock)) return null;
  const tone = stock <= 0 ? 'text-bad' : stock <= 5 ? 'text-warn' : 'text-ink3';
  return (
    <span className={cn(chromeText.xs, 'tabular-nums', tone)}>
      {stock <= 0 ? 'Out of stock' : `${formatQuantity(stock)} left`}
    </span>
  );
}

export function ResultButton({
  title,
  detail,
  price,
  stock,
  quickKey = null,
  onClick,
  disabled,
}: {
  readonly title: string;
  readonly detail: string;
  readonly price: string;
  readonly stock?: number | undefined;
  readonly quickKey?: number | null;
  readonly onClick: () => void;
  readonly disabled?: boolean;
}) {
  return (
    <li>
      <button
        type="button"
        disabled={disabled}
        onClick={onClick}
        aria-keyshortcuts={quickKey ? `Alt+${quickKey}` : undefined}
        className={cn(
          focusRing,
          'flex min-h-9 w-full items-baseline gap-3 rounded-md px-3 py-2 text-start hover:bg-panel2 disabled:opacity-60',
        )}
      >
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate text-ink')}>{title}</span>
          {detail && (
            <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{detail}</span>
          )}
        </span>
        <StockBadge stock={stock} />
        <span className={cn(chromeText.sm, 'erp-num shrink-0 text-ink2')}>{price}</span>
        {quickKey && <QuickKey value={quickKey} className="self-center" />}
      </button>
    </li>
  );
}

export function ProductTile({
  product,
  price,
  stock,
  quickKey,
  busy,
  disabled,
  onClick,
}: {
  readonly product: ErpRecord;
  readonly price: string;
  readonly stock?: number | undefined;
  readonly quickKey: number | null;
  readonly busy: boolean;
  readonly disabled: boolean;
  readonly onClick: () => void;
}) {
  const name = pickRecordLabel(product);
  return (
    <li className="min-w-0">
      <button
        type="button"
        disabled={disabled}
        onClick={onClick}
        data-erp-hue={hueForName(name)}
        aria-keyshortcuts={quickKey ? `Alt+${quickKey}` : undefined}
        className={cn(
          focusRing,
          'relative flex h-full w-full min-w-0 flex-col items-start gap-1.5 rounded-[var(--radius)] border border-edge bg-panel p-2 text-start transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)] disabled:opacity-60 motion-reduce:transition-none',
        )}
      >
        <Monogram name={name} size="sm" />
        <span className={cn(chromeText.xs, 'line-clamp-2 font-medium text-ink')}>{name}</span>
        <div className="mt-auto flex w-full items-baseline justify-between gap-1">
          <span className={cn(chromeText.xs, 'tabular-nums text-ink3')}>
            {busy ? 'Loading…' : price}
          </span>
          <StockBadge stock={stock} />
        </div>
        {quickKey && <QuickKey value={quickKey} className="absolute end-1.5 top-1.5" />}
      </button>
    </li>
  );
}
