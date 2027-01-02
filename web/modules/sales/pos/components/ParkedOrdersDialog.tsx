import { useState } from 'react';
import { ClockIcon, PauseCircleIcon, PlayIcon, SearchIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, TextInput } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { itemsInCart } from '../lib/cart';
import { parkedTitle, type ParkedCart } from '../lib/parked';

export function holdAgeLabel(parkedAt: string, now: number): string {
  const ts = Date.parse(parkedAt);
  if (!Number.isFinite(ts)) return '';
  const mins = Math.max(0, Math.floor((now - ts) / 60_000));
  if (mins < 1) return 'now';
  if (mins < 60) return `${mins}m`;
  const hrs = Math.floor(mins / 60);
  return `${hrs}h ${mins % 60}m`;
}

/**
 * Searchable Parked Orders modal for managing multiple held carts with elapsed
 * hold timers, customer names, notes, totals, and 1-click resume or discard.
 */
export function ParkedOrdersDialog({
  open,
  carts,
  money,
  onResume,
  onDrop,
  onClose,
}: {
  readonly open: boolean;
  readonly carts: readonly ParkedCart[];
  readonly money: (n: number) => string;
  readonly onResume: (id: string) => void;
  readonly onDrop: (cart: ParkedCart) => void;
  readonly onClose: () => void;
}) {
  const [query, setQuery] = useState('');
  const term = query.trim().toLowerCase();
  const now = Date.now();
  const visible = carts.filter((cart) => {
    if (!term) return true;
    return [parkedTitle(cart), cart.customerName, cart.note, ...cart.lines.map((l) => l.name)].some(
      (v) =>
        String(v ?? '')
          .toLowerCase()
          .includes(term),
    );
  });

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="medium"
      hue="emerald"
      title={`Parked orders (${carts.length})`}
      subtitle="Resume any held order or discard carts shoppers left behind."
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <PauseCircleIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={<ErpDialogCancel>Close</ErpDialogCancel>}
    >
      <div className="flex flex-col gap-3">
        {carts.length > 2 && (
          <div className="relative">
            <SearchIcon
              aria-hidden="true"
              className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
            />
            <TextInput
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search by customer, item, or hold note…"
              aria-label="Search parked orders"
              className="h-8 ps-8 text-xs"
            />
          </div>
        )}
        {visible.length === 0 ? (
          <EmptyState
            className="py-6"
            icon={<PauseCircleIcon />}
            title={term ? 'No matching parked orders' : 'No parked orders'}
            hint={term ? 'Try another search term.' : 'Press F4 to park the active order.'}
          />
        ) : (
          <ul aria-label="Parked orders list" className="m-0 flex list-none flex-col gap-1.5 p-0">
            {visible.map((cart) => {
              const title = parkedTitle(cart);
              const age = holdAgeLabel(cart.parkedAt, now);
              const count = itemsInCart(cart.lines);
              const total = cart.server?.total ?? 0;
              return (
                <li
                  key={cart.id}
                  className="flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel p-2.5 hover:border-[var(--eh-line)]"
                >
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => {
                      onResume(cart.id);
                      onClose();
                    }}
                    className={cn(focusRing, 'min-w-0 flex-1 rounded text-start')}
                  >
                    <div className="flex items-center gap-2">
                      <span className={cn(chromeText.sm, 'truncate font-semibold text-ink')}>
                        <bdi dir="auto">{title}</bdi>
                      </span>
                      {age && (
                        <span
                          className={cn(
                            chromeText.xs,
                            'inline-flex shrink-0 items-center gap-0.5 rounded-full bg-panel2 px-1.5 text-ink3 tabular-nums',
                          )}
                        >
                          <ClockIcon className="size-3" aria-hidden="true" />
                          {age}
                        </span>
                      )}
                    </div>
                    <p className={cn(chromeText.xs, 'm-0 mt-0.5 truncate text-ink3')}>
                      {countOf(count, 'item')}
                      {total > 0 ? ` · ${money(total)}` : ''}
                      {cart.note ? ` · ${cart.note}` : ''}
                    </p>
                  </button>
                  <Btn
                    size="xs"
                    variant="primary"
                    icon={<PlayIcon className="size-3" />}
                    onClick={() => {
                      onResume(cart.id);
                      onClose();
                    }}
                  >
                    Resume
                  </Btn>
                  <Btn
                    size="xs"
                    variant="quiet"
                    aria-label={`Discard ${title}`}
                    icon={<Trash2Icon className="size-3.5 text-bad" />}
                    onClick={() => onDrop(cart)}
                  />
                </li>
              );
            })}
          </ul>
        )}
      </div>
    </ErpDialog>
  );
}
