import { PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatTime } from '@erp/kit/format';
import { itemsInCart } from '../lib/cart';
import { parkedTitle, type ParkedCart } from '../lib/parked';
import { holdAgeLabel } from './ParkedOrdersDialog';

/** Compact order tabs in the Register Bar with hold-age badges and overflow trigger. */
export function RegisterOrderTabs({
  carts,
  title,
  count,
  money,
  onNew,
  onResume,
  onDrop,
  onOpenAllParked,
}: {
  readonly carts: readonly ParkedCart[];
  readonly title: string;
  readonly count: number;
  readonly money: (n: number) => string;
  readonly onNew: (() => void) | null;
  readonly onResume: (id: string) => void;
  readonly onDrop: (cart: ParkedCart) => void;
  readonly onOpenAllParked: () => void;
}) {
  const now = Date.now();
  const inlineCarts = carts.slice(0, 3);
  const overflowCount = Math.max(0, carts.length - inlineCarts.length);
  const tab = cn(
    chromeText.xs,
    focusRing,
    'flex h-8 min-w-0 max-w-44 touch-manipulation items-center gap-1.5 rounded-[var(--radius)] border px-2.5 font-medium transition-[color,background-color,border-color,transform] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] pointer-coarse:min-h-10 motion-reduce:transition-none',
  );
  return (
    <nav aria-label="Open orders" className="flex min-w-0 flex-1 items-center gap-1">
      <ul className="pos-scroll m-0 flex min-w-0 list-none items-center gap-1 overflow-x-auto p-0.5">
        <li className="shrink-0">
          <span
            aria-current="true"
            className={cn(tab, 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-ink')}
          >
            <bdi dir="auto" className="truncate">
              {title}
            </bdi>
            {count > 0 && (
              <span className="min-w-4 shrink-0 rounded-full bg-[var(--eh-soft-2)] px-1.5 py-0.5 text-center text-xs leading-none font-semibold tabular-nums text-[var(--eh-ink)]">
                {formatCount(count)}
              </span>
            )}
          </span>
        </li>
        {inlineCarts.map((cart) => {
          const name = parkedTitle(cart);
          const age = holdAgeLabel(cart.parkedAt, now);
          const detail = [
            countOf(itemsInCart(cart.lines), 'item'),
            cart.server && cart.server.total > 0 ? money(cart.server.total) : '',
            formatTime(cart.parkedAt) ? `parked ${formatTime(cart.parkedAt)}` : '',
          ]
            .filter(Boolean)
            .join(' · ');
          return (
            <li key={cart.id} className="flex shrink-0 items-center">
              <button
                tabIndex={0}
                type="button"
                title={detail}
                aria-label={`Open ${name}, ${detail}`}
                onClick={() => onResume(cart.id)}
                className={cn(
                  tab,
                  'rounded-e-none border-edge bg-panel text-ink2 hover:border-[var(--eh-line)] hover:text-ink active:scale-[0.98]',
                )}
              >
                <bdi dir="auto" className="truncate">
                  {name}
                </bdi>
                {age && <span className="shrink-0 text-ink3 tabular-nums">{age}</span>}
              </button>
              <button
                tabIndex={0}
                type="button"
                aria-label={`Discard ${name}`}
                title={`Discard ${name}`}
                onClick={() => onDrop(cart)}
                className={cn(
                  focusRing,
                  'grid h-8 w-7 touch-manipulation place-items-center rounded-e-[var(--radius)] border border-s-0 border-edge bg-panel text-ink3 transition-[color,background-color,border-color,transform] duration-150 hover:bg-badbg/40 hover:text-bad active:scale-[0.96] pointer-coarse:min-h-10 pointer-coarse:min-w-10 motion-reduce:transition-none',
                )}
              >
                <Trash2Icon aria-hidden="true" className="size-3" />
              </button>
            </li>
          );
        })}
        {overflowCount > 0 && (
          <li className="shrink-0">
            <button
              tabIndex={0}
              type="button"
              onClick={onOpenAllParked}
              className={cn(
                tab,
                'border-edge bg-panel2 text-ink2 hover:border-[var(--eh-line)] hover:text-ink',
              )}
            >
              +{overflowCount} parked
            </button>
          </li>
        )}
      </ul>
      {onNew && (
        <Btn
          size="xs"
          variant="ghost"
          className="h-8 shrink-0 pointer-coarse:min-h-10"
          icon={<PlusIcon className="size-3.5" />}
          title="Park this order and start another (F4)"
          onClick={onNew}
        >
          <span className="max-xl:sr-only">New</span>
        </Btn>
      )}
    </nav>
  );
}
