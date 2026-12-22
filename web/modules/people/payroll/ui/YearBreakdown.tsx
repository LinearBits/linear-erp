import { chromeText, cn } from '@linearbits/sdk/ui';
import { Sheet } from '@erp/components/Sheet';
import { countOf, formatMoney, formatPercent } from '@erp/kit/format';
import { effectiveTaxRate, employerCost, PAY_COLUMNS, type YearEmployee } from '../lib/yearSummary';

export function YearBreakdown({
  employee,
  year,
  currency,
  onClose,
}: {
  readonly employee: YearEmployee | null;
  readonly year: number;
  readonly currency: string | undefined;
  readonly onClose: () => void;
}) {
  return (
    <Sheet
      open={!!employee}
      title={employee ? `${employee.name} · ${year}` : 'Pay breakdown'}
      onClose={onClose}
    >
      {employee && (
        <div className="space-y-4 print:hidden">
          <div className="rounded-[var(--radius)] border border-edge bg-panel2 p-4">
            <p className={cn(chromeText.xs, 'text-ink2')}>
              Net pay · {countOf(employee.payslips, 'payslip')}
            </p>
            <p className="erp-num mt-1 text-xl font-semibold text-ink" translate="no">
              {formatMoney(employee.totals.net, currency)}
            </p>
          </div>
          <dl aria-label="Pay breakdown" className={cn(chromeText.sm, 'divide-y divide-edge')}>
            {PAY_COLUMNS.map(({ key, label }) => (
              <div key={key} className="flex flex-wrap items-baseline justify-between gap-1 py-2">
                <dt className="text-ink2">{label}</dt>
                <dd
                  className={cn('erp-num text-ink', key === 'net' && 'font-semibold')}
                  translate="no"
                >
                  {formatMoney(employee.totals[key], currency)}
                </dd>
              </div>
            ))}
            <div className="flex flex-wrap items-baseline justify-between gap-1 py-3 font-semibold text-ink">
              <dt>Employer cost</dt>
              <dd className="erp-num" translate="no">
                {formatMoney(employerCost(employee.totals), currency)}
              </dd>
            </div>
          </dl>
          {employee.totals.gross > 0 && (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Tax withheld · {formatPercent(effectiveTaxRate(employee.totals) * 100)} of gross pay
            </p>
          )}
        </div>
      )}
    </Sheet>
  );
}
