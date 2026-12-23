import { useState } from 'react';
import { HistoryIcon } from 'lucide-react';
import type { RecordExtensionProps } from '@linearbits/sdk';
import { cn, Pager } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { CUSTOMER_LEDGER_PAGE, useCustomerLedger } from '../lib/loyaltyApi';
import { ledgerSource, signedPoints } from '../lib/loyaltyHub';
import { ledgerEntryType } from '../lib/loyaltyOptions';

const COLUMNS: readonly DataTableColumn<ErpRecord>[] = [
  {
    key: 'created_at',
    header: 'When',
    render: (row) => <Timestamp value={row['created_at']} />,
  },
  {
    key: 'transaction_type',
    header: 'What happened',
    render: (row) => <StatusChip option={ledgerEntryType(row)} />,
  },
  { key: 'reference_type', header: 'From', render: ledgerSource },
  {
    key: 'points',
    header: 'Points',
    align: 'right',
    render: (row) => {
      const points = Number(row['points']) || 0;
      return (
        <span className={cn('erp-num', points > 0 ? 'text-good' : 'text-ink2')}>
          {signedPoints(points)}
        </span>
      );
    },
  },
  {
    key: 'balance_after',
    header: 'Balance after',
    align: 'right',
    render: (row) => (
      <span className="erp-num">{formatCount(Number(row['balance_after']) || 0)}</span>
    ),
  },
];

/** Every point one customer earned, spent, or was given, newest first. */
export default function CustomerPointsHistory({ recordId }: RecordExtensionProps) {
  const [page, setPage] = useState(0);
  const ledger = useCustomerLedger(recordId, page);
  const pageCount = Math.ceil((ledger.data?.total ?? 0) / CUSTOMER_LEDGER_PAGE);
  if (ledger.error && !ledger.data) {
    return (
      <LoadFailed
        bare
        title="Could not load their points."
        error={ledger.error}
        onRetry={ledger.reload}
      />
    );
  }
  return (
    <>
      <DataTable
        label="Points history"
        columns={COLUMNS}
        rows={ledger.data?.items ?? []}
        rowKey={(row, index = 0) => String(row.id ?? index)}
        loading={ledger.loading}
        failed={ledger.error !== null}
        empty={{
          icon: <HistoryIcon />,
          title: 'No points yet',
          hint: 'Points from sales, returns, and changes made by hand show here.',
        }}
      />
      {pageCount > 1 && (
        <Pager
          className="border-t border-edge py-2"
          page={page}
          pageCount={pageCount}
          onPageChange={setPage}
          label="Points history pages"
        />
      )}
    </>
  );
}
