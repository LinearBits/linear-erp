import { chromeText, cn } from '@linearbits/sdk/ui';
import { PAYSLIP_SECTION_TITLES, payslipSections, type PayslipRow } from '../lib/payslip';

/** A payslip's rows under their section headings, figures aligned at the end. */
export function StatementTable({
  rows,
  money,
}: {
  readonly rows: readonly PayslipRow[];
  readonly money: (amount: number) => string;
}) {
  return (
    <table className={cn(chromeText.sm, 'w-full border-collapse')}>
      <caption className="sr-only">What the payslip pays, deducts, and costs the employer</caption>
      <thead>
        <tr>
          <th scope="col" className="p-0">
            <span className="sr-only">Line</span>
          </th>
          <th scope="col" className="p-0">
            <span className="sr-only">Amount</span>
          </th>
        </tr>
      </thead>
      {payslipSections(rows).map((group, index) => (
        <tbody key={`${group.section}-${index}`}>
          <tr>
            <th
              colSpan={2}
              scope="rowgroup"
              className={cn(
                chromeText.xs,
                'bg-[var(--eh-soft)] px-2.5 py-1.5 text-start font-semibold tracking-wide text-[var(--eh-ink)] uppercase',
              )}
            >
              {PAYSLIP_SECTION_TITLES[group.section]}
            </th>
          </tr>
          {group.rows.map((row) => (
            <tr
              key={row.key}
              className={cn(
                'border-b border-edge',
                row.total && 'border-b-2 border-edge2 font-semibold text-ink',
              )}
            >
              <th
                scope="row"
                className={cn(
                  'px-2.5 py-1.5 text-start',
                  row.total ? 'font-semibold' : 'font-normal text-ink2',
                )}
              >
                {row.label}
              </th>
              <td
                className={cn(
                  'erp-num px-2.5 py-1.5',
                  !row.total && row.amount < 0 ? 'text-bad' : 'text-ink',
                )}
              >
                {money(row.amount)}
              </td>
            </tr>
          ))}
        </tbody>
      ))}
    </table>
  );
}
