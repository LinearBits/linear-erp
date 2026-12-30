import { Link } from 'react-router-dom';
import { ShoppingCartIcon, StoreIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatMoney, hourLabel } from '@erp/kit/format';
import { Monogram, ToneDot } from '@erp/components/CommerceBlocks';
import { heartbeat, shiftLength, type Heartbeat, type TillCard } from '../lib/liveTills';

const HEARTBEAT: Readonly<
  Record<Heartbeat, { label: string; tone: 'good' | 'warn' | 'bad' | 'neutral' }>
> = {
  live: { label: 'Terminal live', tone: 'good' },
  quiet: { label: 'Terminal quiet', tone: 'warn' },
  silent: { label: 'Terminal silent', tone: 'bad' },
  none: { label: 'Browser till', tone: 'neutral' },
};

/** One register on the live board: its open shift, live cart, and terminal heartbeat. */
export function TillTile({
  card,
  now,
  currency,
  liveCart,
  canSell,
}: {
  readonly card: TillCard;
  readonly now: number;
  readonly currency: string | undefined;
  readonly liveCart: {
    readonly items: number;
    readonly total: number | null;
    readonly currency?: string;
  } | null;
  readonly canSell: boolean;
}) {
  const session = card.session;
  const money = (value: unknown) => formatMoney(Number(value) || 0, currency);
  const beat = session ? HEARTBEAT[heartbeat(session['last_heartbeat'], now)] : null;
  const cashier = session ? String(session['cashier_name'] ?? '') || 'Cashier' : '';
  return (
    <li
      className={cn(
        'erp-card flex flex-col gap-2 rounded-[var(--radius)] border p-3',
        !session && 'opacity-80',
      )}
    >
      <div className="flex items-center gap-2">
        <span aria-hidden="true" className={cn('erp-chip size-8', session && 'erp-chip--solid')}>
          <StoreIcon className="size-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
            {card.registerName}
          </span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            {card.location || '—'}
          </span>
        </span>
        <span
          className={cn(
            chromeText.xs,
            'inline-flex items-center gap-1.5 font-medium',
            session ? 'text-good' : 'text-ink3',
          )}
        >
          <ToneDot tone={session ? 'good' : 'neutral'} />
          {session ? 'Open' : session === null ? 'Closed' : 'Unknown'}
        </span>
      </div>
      {session ? (
        <>
          <div className="flex items-center gap-2">
            <Monogram name={cashier} size="sm" />
            <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>{cashier}</span>
            <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
              {shiftLength(session['opened_at'], now)}
            </span>
          </div>
          <dl className={cn(chromeText.xs, 'm-0 grid grid-cols-3 gap-2')}>
            <div>
              <dt className="text-ink3">Shift sales</dt>
              <dd className="m-0 font-semibold text-ink tabular-nums">
                {money(session['total_sales'])}
              </dd>
            </div>
            <div>
              <dt className="text-ink3">Sales</dt>
              <dd className="m-0 font-semibold text-ink tabular-nums">
                {formatCount(Number(session['total_transactions']) || 0)}
              </dd>
            </div>
            <div>
              <dt className="text-ink3">Float</dt>
              <dd className="m-0 font-semibold text-ink tabular-nums">
                {money(session['opening_balance'])}
              </dd>
            </div>
          </dl>
          {liveCart ? (
            <p
              className={cn(
                chromeText.xs,
                'flex items-center gap-1.5 rounded bg-[var(--eh-soft)] px-2 py-1 font-medium text-[var(--eh-ink)]',
              )}
            >
              <ShoppingCartIcon aria-hidden="true" className="size-3.5" />
              {`Ringing up ${countOf(liveCart.items, 'item')}`}
              {liveCart.total !== null && (
                <span className="ms-auto tabular-nums">
                  {formatMoney(liveCart.total, liveCart.currency || currency)}
                </span>
              )}
            </p>
          ) : null}
          <div className="flex flex-wrap items-center gap-2">
            {beat && (
              <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3')}>
                <ToneDot tone={beat.tone} />
                {beat.label}
              </span>
            )}
            {canSell && (
              <Link
                to={`${erpModulePath('pos', 'sell')}?till=${encodeURIComponent(String(session.id ?? ''))}`}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'ms-auto rounded font-medium text-[var(--eh-ink)] hover:underline',
                )}
              >
                Sell here
              </Link>
            )}
          </div>
        </>
      ) : (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {session === undefined
            ? 'Shift status unavailable'
            : card.drawer !== null
              ? `Drawer left with ${money(card.drawer)}`
              : 'No shift open'}
        </p>
      )}
    </li>
  );
}

/** Today's takings per trading hour as bars, with the same figures as a table for screen readers. */
export function HourlyTakings({
  hours,
  currency,
}: {
  readonly hours: readonly {
    readonly hour: number;
    readonly amount: number;
    readonly count: number;
  }[];
  readonly currency: string | undefined;
}) {
  const hourMax = Math.max(0, ...hours.map((h) => h.amount));
  return (
    <>
      <div className="flex h-36 items-end gap-1" aria-hidden="true">
        {hours.map((h) => (
          <div key={h.hour} className="flex h-full min-w-0 flex-1 flex-col justify-end gap-1">
            <div
              className="w-full rounded-t-sm bg-[linear-gradient(180deg,var(--eh-2),var(--eh))]"
              style={{
                height: `${hourMax > 0 ? Math.max(h.amount > 0 ? 4 : 0, (h.amount / hourMax) * 100) : 0}%`,
              }}
              title={`${hourLabel(h.hour)} · ${formatMoney(h.amount, currency)}`}
            />
            <span className={cn(chromeText.xs, 'text-center text-ink3 tabular-nums')}>
              {h.hour}
            </span>
          </div>
        ))}
      </div>
      <table className="sr-only">
        <caption>Takings by hour of the company day</caption>
        <thead>
          <tr>
            <th scope="col">Hour</th>
            <th scope="col">Takings</th>
            <th scope="col">Sales</th>
          </tr>
        </thead>
        <tbody>
          {hours.map((h) => (
            <tr key={h.hour}>
              <th scope="row">{hourLabel(h.hour)}</th>
              <td>{formatMoney(h.amount, currency)}</td>
              <td>{formatCount(h.count)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
