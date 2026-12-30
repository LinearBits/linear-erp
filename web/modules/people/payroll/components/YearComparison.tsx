import { formatMoney, formatPercent } from '@erp/kit/format';
import { ErpSection } from '@erp/components/PageKit';
import { DataTable } from '@erp/components/DataTable';
import { CalendarRangeIcon } from 'lucide-react';
import { employerCost, type YearSummary } from '../lib/yearSummary';

export function YearComparison({
  current,
  previous,
  currency,
}: {
  readonly current: YearSummary;
  readonly previous: YearSummary;
  readonly currency: string | undefined;
}) {
  const money = (value: number) => formatMoney(value, currency);
  const rows = [
    { name: 'Gross pay', current: current.totals.gross, previous: previous.totals.gross },
    { name: 'Tax withheld', current: current.totals.tax, previous: previous.totals.tax },
    { name: 'Net pay', current: current.totals.net, previous: previous.totals.net },
    {
      name: 'Employer cost',
      current: employerCost(current.totals),
      previous: employerCost(previous.totals),
    },
  ];
  return (
    <ErpSection title="Year comparison" description="Company totals for issued payslips." landmark>
      <DataTable
        label="Payroll year comparison"
        empty={{ icon: <CalendarRangeIcon />, title: 'No payroll totals' }}
        rows={rows}
        rowKey={(row) => row.name}
        columns={[
          { key: 'name', header: 'Pay', render: (row) => row.name },
          {
            key: 'previous',
            header: String(previous.year),
            align: 'right',
            render: (row) => money(row.previous),
          },
          {
            key: 'current',
            header: String(current.year),
            align: 'right',
            render: (row) => money(row.current),
          },
          {
            key: 'change',
            header: 'Change',
            align: 'right',
            render: (row) => money(row.current - row.previous),
          },
          {
            key: 'percent',
            header: 'Change %',
            align: 'right',
            render: (row) =>
              row.previous
                ? formatPercent(((row.current - row.previous) * 100) / Math.abs(row.previous))
                : '—',
          },
        ]}
      />
    </ErpSection>
  );
}
