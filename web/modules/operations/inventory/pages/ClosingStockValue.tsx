import { useMemo } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatDateTime, formatMoney } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection } from '@erp/components/PageKit';
import type { AccountComparison, ClosingValuation } from '../lib/valuation';

/**
 * A day's closing stock value: what it is made of, and the inventory accounts
 * it should agree with at the end of the same day.
 */
export function ClosingStockValue({
  closing,
  inWarehouses,
  currency,
}: {
  readonly closing: ClosingValuation['closing'];
  readonly inWarehouses: number;
  readonly currency: string | undefined;
}) {
  const money = (value: number) => formatMoney(value, currency);
  const parts = [
    { label: 'In warehouses', value: inWarehouses },
    { label: 'On the way between warehouses', value: closing.inTransit },
    ...(closing.lateCount > 0
      ? [
          {
            label: `Entered after the day closed (${countOf(closing.lateCount, 'movement')})`,
            value: closing.lateValue,
          },
        ]
      : []),
  ];
  const columns = useMemo((): DataTableColumn<AccountComparison>[] => {
    const amount = (value: number) => (
      <span className="erp-num">{formatMoney(value, currency)}</span>
    );
    return [
      { key: 'account', header: 'Account', render: (a) => a.name },
      { key: 'stock', header: 'Stock', align: 'right', render: (a) => amount(a.stock) },
      { key: 'ledger', header: 'Ledger', align: 'right', render: (a) => amount(a.ledger) },
      {
        key: 'difference',
        header: 'Difference',
        align: 'right',
        render: (a) => (
          <span
            className={cn('erp-num font-medium', a.difference === 0 ? 'text-ink' : 'text-warn')}
          >
            {formatMoney(a.difference, currency)}
          </span>
        ),
      },
    ];
  }, [currency]);
  const differs = closing.accounts.some((account) => account.difference !== 0);

  return (
    <ErpSection
      title={`Closing value on ${dayMediumLabel(closing.asOf)}`}
      description="Compare it with your inventory accounts before you close the period."
    >
      {closing.estimated && (
        <p
          role="status"
          className={cn(
            chromeText.xs,
            'mx-3 mt-2 rounded-[var(--radius)] bg-warnbg px-3 py-2 text-warn',
          )}
        >
          {`Estimated. No closing value was recorded when this day ended, so the quantities were worked back from ${formatDateTime(closing.valuedAt)} and valued at the costs of that moment.`}
        </p>
      )}
      <dl className={cn(chromeText.sm, 'm-0 flex max-w-xl flex-col gap-1.5 px-3 py-2')}>
        {parts.map((part) => (
          <div key={part.label} className="flex items-baseline justify-between gap-4">
            <dt className="text-ink2">{part.label}</dt>
            <dd className="erp-num text-ink">{money(part.value)}</dd>
          </div>
        ))}
        <div className="flex items-baseline justify-between gap-4 border-t border-edge pt-1.5">
          <dt className="font-medium text-ink">Closing value</dt>
          <dd className="erp-num font-semibold text-ink">{money(closing.total)}</dd>
        </div>
      </dl>
      {closing.accounts.length > 0 && (
        <div className="border-t border-edge">
          <DataTable
            label="Closing stock value and the inventory accounts"
            columns={columns}
            rows={closing.accounts}
            rowKey={(account) => account.id}
            empty={{ title: 'No inventory account to compare with' }}
          />
          <p className={cn(chromeText.xs, 'px-3 py-2 text-ink3')}>
            {differs
              ? 'A difference usually comes from a journal posted by hand to an inventory account, or from stock and opening balances entered on different days. Small ones are rounding.'
              : 'Stock agrees with the ledger on this day.'}
          </p>
        </div>
      )}
    </ErpSection>
  );
}
