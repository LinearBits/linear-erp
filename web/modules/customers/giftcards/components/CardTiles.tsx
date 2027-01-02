import type { ReactNode } from 'react';
import { CreditCardIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { ErpGrid } from '@erp/components/PageKit';
import { BalanceBar } from './BalanceBar';
import {
  cardCurrency,
  cardStatus,
  effectiveCardStatus,
  formatDay,
  knownBalance,
} from '../lib/giftCards';

const TILE_MIN = '15rem';

interface CursorProps {
  readonly 'data-active': 'true' | undefined;
  readonly ref: ((node: HTMLElement | null) => void) | undefined;
}

export interface CardsEmpty {
  readonly icon: ReactNode;
  readonly title: string;
  readonly hint: string;
  readonly action?: ReactNode;
}

/** The cards as tiles: balance against the first value at a glance; a tile opens its card. */
export function CardTiles({
  rows,
  currency,
  loading,
  empty,
  showDates,
  rowProps,
  onOpen,
}: {
  readonly rows: readonly ErpRecord[];
  readonly currency: string | undefined;
  readonly loading: boolean;
  readonly empty: CardsEmpty;
  /** Shows each card's expiry. */
  readonly showDates: boolean;
  /** The keyboard cursor's marks for a tile (`useListCursor`'s `rowProps`): `j`/`k` move it. */
  readonly rowProps?: ((key: string) => CursorProps) | undefined;
  readonly onOpen: (card: ErpRecord) => void;
}) {
  if (rows.length === 0) {
    if (loading) {
      return (
        <ErpGrid min={TILE_MIN} role="status" aria-busy="true" label="Loading gift cards">
          {Array.from({ length: 6 }, (_, i) => (
            <Skeleton key={i} className="h-32 w-full" />
          ))}
        </ErpGrid>
      );
    }
    return (
      <EmptyState
        className="py-10"
        icon={empty.icon}
        title={empty.title}
        hint={empty.hint}
        action={empty.action}
      />
    );
  }
  return (
    <ErpGrid as="ul" min={TILE_MIN} label="Gift cards" aria-busy={loading || undefined}>
      {rows.map((card, i) => {
        const money = (value: number) => formatMoney(value, cardCurrency(card, currency));
        const known = knownBalance(card);
        const balance = known ?? 0;
        const rawInitial = card['initial_balance'];
        const hasInitial =
          typeof rawInitial === 'number' ||
          (typeof rawInitial === 'string' && rawInitial.trim() !== '');
        const parsedInitial = hasInitial ? Number(rawInitial) : NaN;
        const initialKnown =
          Number.isFinite(parsedInitial) && parsedInitial >= 0 ? parsedInitial : null;
        const initial = initialKnown ?? 0;
        return (
          <li key={String(card.id ?? i)}>
            <button
              type="button"
              tabIndex={0}
              {...rowProps?.(String(card.id ?? ''))}
              onClick={() => onOpen(card)}
              className={cn(
                focusRing,
                'flex h-full w-full flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-[var(--erp-panel-pad,0.75rem)] text-start transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)] data-[active=true]:border-[var(--eh-line)] data-[active=true]:bg-[var(--eh-soft)] data-[active=true]:ring-2 data-[active=true]:ring-[var(--eh-line)] motion-reduce:transition-none',
              )}
            >
              <span className="flex w-full items-center gap-2">
                <span aria-hidden="true" className="erp-chip erp-chip--solid size-7">
                  <CreditCardIcon className="size-3.5" />
                </span>
                <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-mono text-ink')}>
                  {String(card['card_number'] ?? '—')}
                </span>
                <StatusChip option={cardStatus(effectiveCardStatus(card))} />
              </span>
              <span className="flex items-baseline gap-1.5">
                <span className="text-xl font-semibold tabular-nums text-ink">
                  {known === null ? 'Unavailable' : money(known)}
                </span>
                {initialKnown !== null && (
                  <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {`of ${money(initialKnown)}`}
                  </span>
                )}
              </span>
              <span aria-hidden="true" className="block w-full">
                <BalanceBar balance={balance} initial={initial} />
              </span>
              <span
                className={cn(
                  chromeText.xs,
                  'flex w-full items-center justify-between gap-2 text-ink3',
                )}
              >
                <span className="min-w-0 truncate">
                  {String(card['customer_name'] ?? '') || 'No customer'}
                </span>
                {showDates && (
                  <span className="shrink-0">
                    {card['expiry_date']
                      ? `Expires ${formatDay(card['expiry_date'])}`
                      : 'Never expires'}
                  </span>
                )}
              </span>
            </button>
          </li>
        );
      })}
    </ErpGrid>
  );
}
