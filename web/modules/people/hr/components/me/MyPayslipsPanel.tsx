import { useState } from 'react';
import { BanknoteIcon, PrinterIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpSection } from '@erp/components/PageKit';
import { PeriodStepper } from '@erp/components/PeriodStepper';
import { PrintHtmlPreview } from '@erp/components/PrintHtmlPreview';
import { Sheet } from '@erp/components/Sheet';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { printHtml } from '@erp/components/printFrame';
import { statementRows, type MyPayslip } from '../../lib/payslips';
import { optionOf, PAYSLIP_STATUS } from '../../lib/statuses';
import { payslipDocument } from '../printPayslip';
import { loadMyPayslips } from './loaders';

/** The caller's payslips of a year, with year-to-date totals and a printable statement. */
export function MyPayslipsPanel({ name }: { readonly name: string }) {
  const company = useErpCompany();
  const fallback = useErpCurrency();
  const thisYear = Number(localIsoDay().slice(0, 4));
  const [year, setYear] = useState(thisYear);
  const [open, setOpen] = useState<MyPayslip | null>(null);
  const payslips = useErpResource(`hr:my-payslips:${year}`, loadMyPayslips(year));
  const data = payslips.data;
  const currency = (slip?: MyPayslip) => slip?.currency || fallback;
  const money = (value: number, slip?: MyPayslip) => formatMoney(value, currency(slip));
  const rows = open ? statementRows(open) : [];
  const period = open ? dayRangeLabel(open.start, open.end) : '';
  const documentHtml = open
    ? payslipDocument({
        company: company?.name ?? 'LinearBits',
        employee: name,
        period,
        status: optionOf(PAYSLIP_STATUS, open.status).label,
        rows,
        money: (value) => money(value, open),
      })
    : '';
  const print = () => {
    if (!open) return;
    printHtml(documentHtml);
  };
  return (
    <ErpSection
      padded
      bodyClassName="flex flex-col gap-2"
      title="My payslips"
      description="Approved payslips of the year; open one to print it."
      count={data?.payslips.length}
      resetKeys={[year]}
      actions={
        <PeriodStepper
          label={String(year)}
          unit="year"
          onStep={(step) => setYear((y) => y + step)}
          onToday={() => setYear(thisYear)}
          todayLabel="This year"
          shortcuts
        />
      }
    >
      {payslips.error && !data ? (
        <LoadFailed
          title="Could not load your payslips."
          error={payslips.error}
          onRetry={payslips.reload}
          bare
        />
      ) : !data ? (
        <Skeleton className="h-24 w-full" />
      ) : data.payslips.length === 0 ? (
        <EmptyState
          className="py-4"
          icon={<BanknoteIcon />}
          title={`No payslips in ${year}`}
          hint="A payslip shows here once its payroll run is approved."
        />
      ) : (
        <>
          <p className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
            {`Year to date: ${money(data.yearToDate.gross)} gross · ${money(data.yearToDate.tax)} tax · `}
            <span className="font-semibold text-ink">{`${money(data.yearToDate.net)} net`}</span>
          </p>
          <ul className="flex flex-col divide-y divide-edge">
            {data.payslips.map((slip) => (
              <li key={slip.id}>
                <button
                  tabIndex={0}
                  type="button"
                  onClick={() => setOpen(slip)}
                  className={cn(
                    focusRing,
                    '-mx-1 flex w-[calc(100%+0.5rem)] items-center gap-2 rounded px-1 py-1.5 text-start hover:bg-panel2',
                  )}
                >
                  <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                    {dayRangeLabel(slip.start, slip.end) || 'Payslip'}
                  </span>
                  <StatusChip option={optionOf(PAYSLIP_STATUS, slip.status)} />
                  <span className={cn(chromeText.sm, 'erp-num w-28 font-semibold text-ink')}>
                    {money(slip.totals.net, slip)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <Sheet
        open={open !== null}
        size="xl"
        onClose={() => setOpen(null)}
        title="Payslip"
        subtitle={period}
        footer={
          <>
            <Btn variant="quiet" onClick={() => setOpen(null)}>
              Close
            </Btn>
            <Btn variant="primary" icon={<PrinterIcon className="size-3.5" />} onClick={print}>
              Print or save as PDF
            </Btn>
          </>
        }
      >
        <div className="grid items-start gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1.05fr)]">
          <table className={cn(chromeText.sm, 'w-full')}>
            <caption className="sr-only">{`Payslip ${period}`}</caption>
            <tbody>
              {rows.map((row, i) => (
                <tr
                  key={row.key}
                  className={cn(
                    'border-b border-edge',
                    row.total && 'font-semibold text-ink',
                    i > 0 && rows[i - 1]!.section !== row.section && 'border-t-2 border-t-edge2',
                  )}
                >
                  <th
                    scope="row"
                    className={cn(
                      'py-1.5 pe-2 text-start',
                      row.total ? 'font-semibold' : 'font-normal',
                    )}
                  >
                    {row.section === 'employer' && !row.total
                      ? `${row.label} (employer)`
                      : row.label}
                  </th>
                  <td className="erp-num py-1.5">{money(row.amount, open ?? undefined)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <PrintHtmlPreview
            title={`Payslip ${period} print preview`}
            badge="A4 / PDF"
            html={documentHtml}
            hint="Matches the printable payslip statement."
          />
        </div>
      </Sheet>
    </ErpSection>
  );
}
