import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { visitTime } from './bookingParts';
import { CompanyPage } from './CompanyPage';
import type { OrderCompany, PricedOrder } from './orderApi';

export function OrderFrame({
  company,
  title,
  children,
}: {
  readonly company?: OrderCompany | undefined;
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <CompanyPage company={company} title={title}>
      {children}
    </CompanyPage>
  );
}

const dayOf = (at: Date, timeZone: string) =>
  new Intl.DateTimeFormat('en-CA', { timeZone, dateStyle: 'short' }).format(at);

/** A time of the restaurant's clock, with its day when that is not today. */
export function orderTime(iso: string, timeZone: string, now = new Date()): string {
  const at = new Date(iso);
  const time = visitTime(iso, timeZone);
  if (dayOf(at, timeZone) === dayOf(now, timeZone)) return time;
  const day = new Intl.DateTimeFormat(undefined, { weekday: 'long', timeZone }).format(at);
  return `${day}, ${time}`;
}

/** What the order comes to, as the server worked it out. */
export function OrderTotals({
  order,
  updating = false,
}: {
  readonly order: PricedOrder;
  /** A new total is on its way. */
  readonly updating?: boolean | undefined;
}) {
  const money = (n: number) => formatMoney(n, order.currency);
  const rows = [
    ...(order.service_charge > 0 ? [['Service charge', money(order.service_charge)]] : []),
    ...(order.tax > 0
      ? [[order.prices_include_tax ? 'Tax included' : 'Tax', money(order.tax)]]
      : []),
  ];
  return (
    <dl
      aria-busy={updating}
      className={cn(
        'm-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 border-t border-edge pt-3 text-sm',
        updating && 'opacity-60',
      )}
    >
      {rows.map(([label, amount]) => (
        <div key={label} className="contents">
          <dt className="text-ink2">{label}</dt>
          <dd className="m-0 text-end tabular-nums text-ink">{amount}</dd>
        </div>
      ))}
      <dt className="text-base font-semibold text-ink">Total</dt>
      <dd className="m-0 text-end text-base font-semibold tabular-nums text-ink">
        {money(order.total)}
      </dd>
    </dl>
  );
}

/** What a line is made with, and the guest's note on it. */
export function LineDetail({
  choices,
  note,
}: {
  readonly choices: readonly string[];
  readonly note?: string | undefined;
}) {
  const text = [choices.join(', '), note].filter(Boolean).join(' · ');
  return text ? (
    <span dir="auto" className={cn(chromeText.sm, 'block break-words text-ink3')}>
      {text}
    </span>
  ) : null;
}
