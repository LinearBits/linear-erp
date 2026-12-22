import { HandCoinsIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import type { EntityPage } from '@erp-platform/api/client';
import { countOf } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection } from '@erp/components/PageKit';
import { loadFailureKind } from '../lib/failure';
import { PAYMENT_KIND, paymentMethodLabel } from '../lib/payments';
import { num, text } from '../lib/values';
import { SectionLoadFailed } from './SectionLoadFailed';

/** A run's payments and the ones that came back, newest first. */
export function RunPayments({
  payments,
  names,
  money,
}: {
  readonly payments: ErpResource<EntityPage>;
  /** Employee names by payslip id, for a payment that came back. */
  readonly names: ReadonlyMap<string, string>;
  readonly money: (value: unknown) => string;
}) {
  const failure = loadFailureKind([payments]);
  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'date',
      header: 'Date',
      render: (r) => dayMediumLabel(text(r['payment_date']).slice(0, 10)),
    },
    {
      key: 'kind',
      header: 'Payment',
      render: (r) => (
        <StatusChip
          option={
            PAYMENT_KIND.find((option) => option.value === r['kind']) ?? {
              value: '',
              label: text(r['kind']),
            }
          }
        />
      ),
    },
    {
      key: 'who',
      header: 'Who',
      render: (r) =>
        names.get(text(r['payslip_id'])) || countOf(num(r['payslip_count']), 'employee'),
    },
    { key: 'method', header: 'How', render: (r) => paymentMethodLabel(r['method']) },
    {
      key: 'reference',
      header: 'Reference',
      render: (r) => text(r['kind'] === 'return' ? r['reason'] : r['reference']) || '—',
    },
    {
      key: 'amount',
      header: 'Amount',
      align: 'right',
      render: (r) => (
        <span className={cn(r['kind'] === 'return' && 'text-warn')}>
          {money(r['kind'] === 'return' ? -num(r['amount']) : r['amount'])}
        </span>
      ),
    },
  ];
  return (
    <ErpSection
      title="Payments"
      icon={HandCoinsIcon}
      landmark
      padded
      stack="tight"
      count={payments.data?.items.length}
      description="What this run has paid out. If a transfer fails, open the employee’s payslip and choose Payment failed."
    >
      <SectionLoadFailed
        kind={failure}
        what="the payments"
        error={payments.error}
        onRetry={payments.reload}
      />
      {failure !== 'card' && (
        <DataTable
          label="Payments of this run"
          columns={columns}
          rows={payments.data?.items ?? []}
          rowKey={(r, i) => String(r.id ?? i)}
          loading={payments.loading}
          failed={payments.error !== null}
          empty={{
            icon: <HandCoinsIcon />,
            title: 'No payments listed',
            hint: 'This run was paid before payments were listed one by one. Its journal is in the ledger.',
          }}
        />
      )}
      {payments.data && payments.data.total > payments.data.items.length && (
        <p className={cn(chromeText.xs, 'px-1 text-warn')}>
          {`The latest ${payments.data.items.length} payments are shown.`}
        </p>
      )}
    </ErpSection>
  );
}
