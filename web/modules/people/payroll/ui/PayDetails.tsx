import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { firstDay } from '../lib/labels';
import { payDetailRows } from '../lib/payslip';
import { DayStamp } from './DayStamp';

/** The payslip's Pay details panel: its pay date and the figures the statement does not list. */
export function PayDetails({
  record,
  payDate,
  money,
}: {
  readonly record: ErpRecord;
  readonly payDate: unknown;
  readonly money: (value: number) => string;
}) {
  const items: readonly { readonly label: string; readonly value: ReactNode }[] = [
    { label: 'Pay date', value: <DayStamp day={firstDay(payDate)} /> },
    ...payDetailRows(record, money),
  ];
  return (
    <dl className={cn(chromeText.sm, 'm-0 flex flex-col p-[var(--erp-panel-pad,0.75rem)]')}>
      {items.map(({ label, value }) => (
        <div
          key={label}
          className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 border-b border-edge py-1.5 last:border-b-0"
        >
          <dt className="min-w-0 text-ink3">{label}</dt>
          <dd className="m-0 min-w-0 text-end text-ink tabular-nums [overflow-wrap:anywhere]">
            {value}
          </dd>
        </div>
      ))}
    </dl>
  );
}
