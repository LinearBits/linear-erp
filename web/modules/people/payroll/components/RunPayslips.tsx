import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { ReceiptTextIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { CollectedPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, showingOf } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpSection, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { loadFailureKind } from '../lib/failure';
import { PAYSLIPS_PATH, payslipPath } from '../lib/paths';
import {
  payslipStatusOption,
  RUN_PAYSLIP_SORT,
  sumRunPayslips,
  visibleRunPayslips,
} from '../lib/payslip';
import { matchesQuery, text } from '../lib/values';
import { SectionLoadFailed } from './SectionLoadFailed';

const slipKey = (r: ErpRecord, i: number) => String(r.id ?? i);

/**
 * A run's payslips by name (or a figure), with a search kept in `?q=` and (on
 * a live run) its cancelled payslips behind a switch; a row opens the payslip.
 */
export function RunPayslips({
  runName,
  runStatus,
  slips,
  live,
  money,
}: {
  /** "PR-0004": the run the "All payslips" link searches for. */
  readonly runName: string;
  readonly runStatus: string;
  readonly slips: ErpResource<CollectedPages<ErpRecord>>;
  /** The run's live payslips by name (`visibleRunPayslips`). */
  readonly live: readonly ErpRecord[];
  readonly money: (value: unknown) => string;
}) {
  const navigate = useNavigate();
  const [query, setQuery] = useQueryText('q');
  const [sort, setSort] = useScreenPref<string>('payslip-sort', 'employee');
  const [showCancelled, setShowCancelled] = useScreenPref<boolean>('cancelled-payslips', false);

  const failure = loadFailureKind([slips]);
  const allSlips = useMemo(() => slips.data?.items ?? [], [slips.data]);
  const cancelledCount = allSlips.length - live.length;
  const listed = useMemo(
    () =>
      showCancelled && cancelledCount > 0 ? visibleRunPayslips(allSlips, runStatus, true) : live,
    [showCancelled, cancelledCount, allSlips, runStatus, live],
  );
  const rows = useMemo(
    () =>
      sortRowsBy(
        listed.filter((slip) => matchesQuery(text(slip['employee_name']), query)),
        sort,
        RUN_PAYSLIP_SORT,
      ),
    [listed, query, sort],
  );
  const counted = useMemo(
    () =>
      runStatus === 'cancelled' ? rows : rows.filter((slip) => slip['status'] !== 'cancelled'),
    [rows, runStatus],
  );
  const totals = useMemo(() => sumRunPayslips(counted), [counted]);
  const searching = query.trim() !== '';
  const totalLabel = searching ? `Total of ${formatCount(counted.length)} shown` : 'Total';
  const noMatches = searching && listed.length > 0 && rows.length === 0;
  const open = (r: ErpRecord) => {
    if (typeof r.id === 'string') void navigate(payslipPath(r.id));
  };
  const { activeKey } = useListCursor(rows, slipKey, { onOpen: open });

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'employee',
      header: 'Employee',
      sortable: true,
      render: (r) => (
        <span className="font-medium text-ink">{String(r['employee_name'] ?? '') || '—'}</span>
      ),
    },
    {
      key: 'gross',
      header: 'Gross',
      align: 'right',
      sortable: true,
      render: (r) => money(r['gross_pay']),
    },
    {
      key: 'deductions',
      header: 'Deductions',
      align: 'right',
      sortable: true,
      render: (r) => money(r['total_deductions']),
    },
    {
      key: 'tax',
      header: 'Tax',
      align: 'right',
      sortable: true,
      render: (r) => money(r['tax_amount']),
    },
    {
      key: 'net',
      header: 'Net',
      align: 'right',
      sortable: true,
      render: (r) => <span className="font-semibold text-ink">{money(r['net_pay'])}</span>,
    },
    {
      key: 'status',
      header: 'Status',
      render: (r) => <StatusChip option={payslipStatusOption(r['status'])} />,
    },
  ];

  return (
    <ErpSection
      title="Payslips"
      icon={ReceiptTextIcon}
      landmark
      description="Everyone this run pays, by name. Open a row for the full payslip."
      count={slips.data ? rows.length : undefined}
      padded
      stack="tight"
      actions={
        <SeeAll to={`${PAYSLIPS_PATH}?q=${encodeURIComponent(runName)}`}>All payslips</SeeAll>
      }
    >
      <SectionLoadFailed
        kind={failure}
        what="the payslips"
        error={slips.error}
        onRetry={slips.reload}
      />
      {allSlips.length > 0 && (
        <ErpToolbar
          label="Payslip filters"
          sticky
          start={
            <SearchField
              value={query}
              onChange={setQuery}
              label="Find an employee"
              slashFocus
              className="w-full max-w-xs"
            />
          }
          end={
            cancelledCount > 0 ? (
              <ErpSwitch
                label={`Cancelled payslips (${formatCount(cancelledCount)})`}
                checked={showCancelled}
                onChange={setShowCancelled}
              />
            ) : undefined
          }
        />
      )}
      {noMatches ? (
        <NoMatches
          bare
          query={query}
          title="No payslip matches"
          hint={`Nobody in this run is named like “${query.trim()}”.`}
          onClear={() => setQuery('')}
          clearLabel="Clear the search"
        />
      ) : (
        failure !== 'card' && (
          <DataTable
            label="Payslips in this run"
            columns={columns}
            rows={rows}
            rowKey={slipKey}
            loading={slips.loading}
            failed={slips.error !== null}
            sort={sort}
            onSort={(next) => setSort(next ?? 'employee')}
            activeKey={activeKey}
            onRowActivate={open}
            empty={{
              icon: <ReceiptTextIcon />,
              title: 'This run has no payslips',
              hint:
                runStatus === 'error'
                  ? 'The run failed before payslips were written; its notes say why.'
                  : 'Payslips appear once the run is calculated.',
            }}
            footer={
              <tr className={cn(chromeText.sm, 'font-semibold text-ink')}>
                <th scope="row" className="text-start font-semibold">
                  {counted.length < rows.length ? `${totalLabel}, without cancelled` : totalLabel}
                </th>
                <td className="erp-num">{money(totals.gross)}</td>
                <td className="erp-num">{money(totals.deductions)}</td>
                <td className="erp-num">{money(totals.tax)}</td>
                <td className="erp-num">{money(totals.net)}</td>
                <td />
              </tr>
            }
          />
        )
      )}
      {slips.data?.truncated && (
        <p className={cn(chromeText.xs, 'px-1 text-warn')}>
          {showingOf(slips.data.items.length, slips.data.total, 'payslip')}
        </p>
      )}
    </ErpSection>
  );
}
