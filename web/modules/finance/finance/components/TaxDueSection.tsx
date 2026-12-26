import { useState } from 'react';
import { Link } from 'react-router-dom';
import { BanknoteIcon, CircleCheckIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection } from '@erp/components/PageKit';
import { recordPath } from '../lib/links';
import { rangeTitle } from '../lib/periods';
import { num } from '../lib/statements';
import { TAX_DUE_LABELS, TAX_DUE_TONES, type TaxDueRow } from '../lib/taxDue';
import { PayTaxReturnSheet } from './PayTaxReturnSheet';

const day = (value: unknown) => String(value ?? '').slice(0, 10);

function columns({
  money,
  canPay,
  onPay,
}: {
  readonly money: (value: number) => string;
  readonly canPay: boolean;
  readonly onPay: (row: TaxDueRow) => void;
}): DataTableColumn<TaxDueRow>[] {
  return [
    {
      key: 'return',
      header: 'Return',
      render: ({ taxReturn: r }) => (
        <span className="flex flex-col leading-tight">
          <Link
            to={recordPath('finance', 'tax-returns', r.id)}
            className={cn(
              focusRing,
              'rounded font-medium text-[var(--eh-ink,var(--accent))] hover:underline',
            )}
          >
            {r.report_code ?? 'Tax return'}
          </Link>
          <span className={cn(chromeText.tight, 'text-ink3')}>
            {rangeTitle(day(r.period_start), day(r.period_end))}
          </span>
        </span>
      ),
    },
    {
      key: 'due',
      header: 'Due by',
      render: ({ taxReturn: r, due }) => (
        <span className="flex flex-col items-start gap-0.5 leading-tight">
          <Chip tone={TAX_DUE_TONES[due.state]} icon={null}>
            {TAX_DUE_LABELS[due.state]}
          </Chip>
          <span
            className={cn(chromeText.tight, due.state === 'overdue' ? 'text-bad' : 'text-ink3')}
          >
            {r.due_date ? dayMediumLabel(day(r.due_date)) : 'No due date set'}
          </span>
        </span>
      ),
    },
    {
      key: 'declared',
      header: 'Declared',
      align: 'right',
      render: ({ taxReturn: r }) => money(num(r.amount_due)),
    },
    {
      key: 'left',
      header: 'Left',
      align: 'right',
      render: ({ due }) => (
        <span className="font-medium">
          {money(due.refund ? -due.outstanding : due.outstanding)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: 'Record the payment',
      headerHidden: true,
      align: 'right',
      render: (row) =>
        canPay && (
          <Btn
            size="xs"
            variant="primary"
            icon={<BanknoteIcon className="size-3" />}
            onClick={() => onPay(row)}
          >
            {row.due.refund ? 'Record refund' : 'Record payment'}
          </Btn>
        ),
    },
  ];
}

/**
 * The filed returns with tax still to pay, or a refund still to come, each
 * with the form that records the money.
 */
export function TaxDueSection({
  rows,
  loading,
  failed,
  money,
  canPay,
}: {
  readonly rows: readonly TaxDueRow[];
  readonly loading: boolean;
  readonly failed: boolean;
  readonly money: (value: number) => string;
  readonly canPay: boolean;
}) {
  const [paying, setPaying] = useState<TaxDueRow | null>(null);
  return (
    <ErpSection
      title="Tax to settle"
      count={loading && rows.length === 0 ? undefined : rows.length}
      description="Filed returns with money still to pay or to be refunded. Filing moves a return’s tax to the account Tax due on filed returns, so paying it never changes the next return."
      landmark
    >
      <DataTable
        label="Tax to settle"
        columns={columns({ money, canPay, onPay: setPaying })}
        rows={rows}
        rowKey={(row) => row.taxReturn.id}
        loading={loading}
        failed={failed}
        empty={{
          icon: <CircleCheckIcon />,
          title: 'No tax to pay',
          hint: 'A return shows here once it is filed, until its payment is recorded.',
        }}
      />
      {paying && (
        <PayTaxReturnSheet key={paying.taxReturn.id} row={paying} onClose={() => setPaying(null)} />
      )}
    </ErpSection>
  );
}
