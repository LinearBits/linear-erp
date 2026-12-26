import type { ReactNode } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { paymentMethodLabel } from '../lib/payments';
import { text } from '../lib/values';

const day = (value: unknown) => (text(value) ? dayMediumLabel(text(value).slice(0, 10)) : '');

/** What was agreed and decided about a loan; what is not known yet is left out. */
export function LoanFacts({
  record,
  status,
}: {
  readonly record: ErpRecord;
  readonly status: ErpFieldOption;
}) {
  const facts: readonly { readonly label: string; readonly value: ReactNode }[] = [
    { label: 'Status', value: <StatusChip option={status} /> },
    { label: 'First deduction', value: day(record['first_deduction_date']) },
    { label: 'What it is for', value: text(record['reason']) },
    { label: 'Decision note', value: text(record['decision_note']) },
    { label: 'Approved', value: day(record['approved_at']) },
    { label: 'Paid out', value: day(record['paid_out_on']) },
    {
      label: 'Paid by',
      value: text(record['paid_out_on']) ? paymentMethodLabel(record['payment_method']) : '',
    },
    { label: 'Payment reference', value: text(record['payment_reference']) },
  ];
  return (
    <dl className={cn(chromeText.sm, 'm-0 flex flex-col p-[var(--erp-panel-pad,0.75rem)]')}>
      {facts
        .filter(({ value }) => value !== '')
        .map(({ label, value }) => (
          <div
            key={label}
            className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 border-b border-edge py-1.5 last:border-b-0"
          >
            <dt className="min-w-0 text-ink3">{label}</dt>
            <dd className="m-0 min-w-0 text-end text-ink [overflow-wrap:anywhere]">{value}</dd>
          </div>
        ))}
    </dl>
  );
}
