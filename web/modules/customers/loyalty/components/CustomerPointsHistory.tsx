import { useEffect, useState } from 'react';
import { HistoryIcon } from 'lucide-react';
import type { RecordExtensionProps } from '@linearbits/sdk';
import { Btn, chromeText, cn, INPUT_CLS, Pager } from '@linearbits/sdk/ui';
import { addDays, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { LoadFailed as RefreshFailed, StatusChip } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpToolbar } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Timestamp } from '@erp/components/Timestamp';
import { CUSTOMER_LEDGER_PAGE, useCustomerLedger } from '../lib/loyaltyApi';
import { formatPoints, ledgerSource, signedPoints, summarizeLedger } from '../lib/loyaltyHub';
import { LEDGER_TYPES, ledgerEntryType } from '../lib/loyaltyOptions';

const finiteNum = (value: unknown): number | null => {
  if (value == null || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
};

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
      const points = finiteNum(row['points']);
      if (points === null) return '—';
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
    render: (row) => {
      const balance = finiteNum(row['balance_after']);
      return <span className="erp-num">{balance === null ? '—' : formatPoints(balance)}</span>;
    },
  },
];

/** Every point one customer earned, spent, or was given, newest first. */
export default function CustomerPointsHistory({ recordId }: RecordExtensionProps) {
  return <PointsHistory key={recordId} customerId={recordId} />;
}

function PointsHistory({ customerId }: { readonly customerId: string }) {
  const [page, setPage] = useState(0);
  const [type, setType] = useState('');
  const [days, setDays] = useState('');
  const from = days ? addDays(localIsoDay(), 1 - Number(days)) : '';
  const ledger = useCustomerLedger(customerId, page, { type, from });
  const pageCount = Math.ceil((ledger.data?.total ?? 0) / CUSTOMER_LEDGER_PAGE);
  const rows = ledger.data?.items ?? [];
  const filtered = Boolean(type || days);
  const clear = () => {
    setPage(0);
    setType('');
    setDays('');
  };
  useEffect(() => {
    if (ledger.data && page >= pageCount) setPage(Math.max(0, pageCount - 1));
  }, [ledger.data, page, pageCount]);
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
      <ErpToolbar
        label="Points history filters"
        start={
          <>
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              aria-label="Entry type"
              value={type}
              onChange={(event) => {
                setPage(0);
                setType(event.target.value);
              }}
            >
              <option value="">All entries</option>
              {LEDGER_TYPES.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.value === 'VOID' ? 'Voided or taken back' : option.label}
                </option>
              ))}
            </select>
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              aria-label="History period"
              value={days}
              onChange={(event) => {
                setPage(0);
                setDays(event.target.value);
              }}
            >
              <option value="">All time</option>
              {[7, 30, 90].map((value) => (
                <option key={value} value={value}>
                  Last {value} days
                </option>
              ))}
            </select>
            {filtered && (
              <Btn size="sm" variant="quiet" onClick={clear}>
                Clear filters
              </Btn>
            )}
          </>
        }
        end={
          <ReportCsvButton
            title="Points history"
            label="Download page"
            csvOnly
            disabled={!rows.length || ledger.loading}
            header={['When', 'Entry', 'Source', 'Points', 'Balance after']}
            rows={() =>
              rows.map((row) => [
                String(row['created_at'] ?? ''),
                ledgerEntryType(row).label,
                ledgerSource(row),
                finiteNum(row['points']) ?? '',
                finiteNum(row['balance_after']) ?? '',
              ])
            }
          />
        }
      />
      {ledger.error && (
        <RefreshFailed
          quiet
          what="the latest points"
          error={ledger.error}
          onRetry={ledger.reload}
        />
      )}
      {rows.length > 0 && (
        <p className={cn(chromeText.xs, 'py-2 text-ink3')} aria-live="polite">
          {formatCount(ledger.data?.total ?? 0)} entries
          {rows.every((row) => finiteNum(row['points']) !== null) &&
            ` · Net on this page: ${signedPoints(summarizeLedger(rows).net)} points`}
        </p>
      )}
      <DataTable
        label="Points history"
        columns={COLUMNS}
        rows={rows}
        rowKey={(row, index = 0) => String(row.id ?? index)}
        loading={ledger.loading}
        empty={{
          icon: <HistoryIcon />,
          title: filtered ? 'No entries match these filters' : 'No points yet',
          hint: filtered
            ? 'Choose another period or entry type.'
            : 'Points from sales, returns, and changes made by hand show here.',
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
