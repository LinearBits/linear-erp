import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { ReceiptTextIcon } from 'lucide-react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import type { CollectedPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney, showingOf } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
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
  payslipDifference,
  runDifferences,
  RUN_PAYSLIP_SORT,
  sumRunPayslips,
  visibleRunPayslips,
} from '../lib/payslip';
import { matchesQuery, num, text } from '../lib/values';
import { SectionLoadFailed } from './SectionLoadFailed';

const slipKey = (r: ErpRecord, i: number) => String(r.id ?? i);

/**
 * A run's payslips by name (or a figure), with a search kept in `?q=` and (on
 * a live run) its cancelled payslips behind a switch; a row opens the payslip.
 */
export function RunPayslips({
  runName,
  runStatus,
  run,
  currency,
  current,
  slips,
  live,
  money,
}: {
  /** "PR-0004": the run the "All payslips" link searches for. */
  readonly runName: string;
  readonly runStatus: string;
  readonly run: ErpRecord;
  readonly currency: string | undefined;
  readonly current: boolean;
  readonly slips: ErpResource<CollectedPages<ErpRecord>>;
  /** The run's live payslips by name (`visibleRunPayslips`). */
  readonly live: readonly ErpRecord[];
  readonly money: (value: unknown) => string;
}) {
  const navigate = useNavigate();
  const [query, setQuery] = useQueryText('q');
  const [status, setStatus] = useQueryParam('status', '');
  const [onlyDifferences, setOnlyDifferences] = useQueryParam('differences', '');
  const [sort, setSort] = useScreenPref<string>('payslip-sort', 'employee');
  const [showCancelled, setShowCancelled] = useScreenPref<boolean>('cancelled-payslips', false);

  const slipError = slips.lastError ?? slips.error;
  const failure = loadFailureKind([{ data: slips.data, error: slipError }]);
  const allSlips = useMemo(() => slips.data?.items ?? [], [slips.data]);
  const cancelledCount = allSlips.length - live.length;
  const listed = useMemo(
    () =>
      showCancelled && cancelledCount > 0 ? visibleRunPayslips(allSlips, runStatus, true) : live,
    [showCancelled, cancelledCount, allSlips, runStatus, live],
  );
  const statuses = [...new Set(listed.map((slip) => text(slip['status'])).filter(Boolean))];
  const selectedStatus = statuses.includes(status) ? status : '';
  const reviewable =
    current &&
    !slipError &&
    !slips.loading &&
    Boolean(slips.data) &&
    ['calculated', 'approved', 'partially_paid', 'paid'].includes(runStatus);
  const mixed = listed.some(
    (slip) => text(slip['currency']) && text(slip['currency']) !== currency,
  );
  const differences = useMemo(() => {
    const result = new Map<ErpRecord, number>();
    if (!reviewable || mixed) return result;
    for (const slip of live) {
      const difference = payslipDifference(slip, currency);
      if (difference) result.set(slip, difference);
    }
    return result;
  }, [live, currency, reviewable, mixed]);
  const checking = onlyDifferences === '1' && reviewable && !mixed;
  const complete =
    reviewable && !mixed && !slips.data?.truncated && slips.data?.total === allSlips.length;
  const comparison = complete ? runDifferences(run, live, currency) : null;
  const rows = useMemo(
    () =>
      sortRowsBy(
        listed.filter(
          (slip) =>
            matchesQuery(text(slip['employee_name']), query) &&
            (!selectedStatus || slip['status'] === selectedStatus) &&
            (!checking || differences.has(slip)),
        ),
        sort,
        RUN_PAYSLIP_SORT,
      ),
    [listed, query, sort, selectedStatus, checking, differences],
  );
  const counted = useMemo(
    () =>
      runStatus === 'cancelled' ? rows : rows.filter((slip) => slip['status'] !== 'cancelled'),
    [rows, runStatus],
  );
  const totals = useMemo(() => sumRunPayslips(counted, currency), [counted, currency]);
  const searching = Boolean(query.trim() || selectedStatus || checking);
  const totalLabel =
    searching || slips.data?.truncated ? `Total of ${formatCount(counted.length)} shown` : 'Total';
  const noMatches = searching && listed.length > 0 && rows.length === 0;
  const open = (r: ErpRecord) => {
    if (typeof r.id === 'string') void navigate(payslipPath(r.id));
  };
  const { activeKey } = useListCursor(rows, slipKey, { onOpen: open });

  const slipMoney = (slip: ErpRecord, key: string) => {
    const code = text(slip['currency']);
    return code && code !== currency ? formatMoney(num(slip[key]), code) : money(slip[key]);
  };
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
      render: (r) => slipMoney(r, 'gross_pay'),
    },
    {
      key: 'deductions',
      header: 'Deductions',
      align: 'right',
      sortable: true,
      render: (r) => slipMoney(r, 'total_deductions'),
    },
    {
      key: 'tax',
      header: 'Tax',
      align: 'right',
      sortable: true,
      render: (r) => slipMoney(r, 'tax_amount'),
    },
    {
      key: 'net',
      header: 'Net',
      align: 'right',
      sortable: true,
      render: (r) => (
        <span className="font-semibold text-ink">
          {slipMoney(r, 'net_pay')}
          {differences.has(r) && (
            <span className={cn(chromeText.xs, 'block text-bad')}>
              {money(Math.abs(differences.get(r)!))} {differences.get(r)! > 0 ? 'above' : 'below'}{' '}
              expected
            </span>
          )}
        </span>
      ),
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
        error={slipError}
        onRetry={slips.reload}
      />
      {comparison && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-ink2')}>
          {Object.values(comparison).some((value) => value !== 0)
            ? `Payslips differ from run totals · ${Object.entries(comparison)
                .filter(([, value]) => value !== 0)
                .map(([key, value]) => `${key} ${value > 0 ? '+' : ''}${money(value)}`)
                .join(' · ')}`
            : 'Live payslips match the run totals.'}
        </p>
      )}
      {mixed && (
        <p role="alert" className="text-warn">
          Payslip currencies differ. Check the original payslips before comparing totals.
        </p>
      )}
      {allSlips.length > 0 && (
        <ErpToolbar
          label="Payslip filters"
          sticky
          start={
            <>
              <SearchField
                value={query}
                onChange={setQuery}
                label="Find an employee"
                slashFocus
                className="w-full max-w-xs"
              />
              <select
                className={cn(INPUT_CLS, 'erp-select w-auto')}
                aria-label="Payslip status"
                value={selectedStatus}
                onChange={(event) => setStatus(event.target.value)}
              >
                <option value="">All statuses</option>
                {statuses.map((value) => (
                  <option key={value} value={value}>
                    {payslipStatusOption(value).label}
                  </option>
                ))}
              </select>
              {reviewable && !mixed && (
                <ErpSwitch
                  checked={checking}
                  onChange={(value) => setOnlyDifferences(value ? '1' : null)}
                  label={`Net differences (${formatCount(differences.size)})`}
                />
              )}
            </>
          }
          end={
            cancelledCount > 0 ? (
              <ErpSwitch
                label={`Cancelled payslips (${formatCount(cancelledCount)})`}
                checked={showCancelled}
                onChange={(value) => {
                  setShowCancelled(value);
                  if (!value && selectedStatus === 'cancelled') setStatus(null);
                }}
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
          hint={
            selectedStatus || checking
              ? 'Try another name or clear the status and net filters.'
              : `Nobody in this run is named like “${query.trim()}”.`
          }
          onClear={() => {
            setQuery('');
            setStatus(null);
            setOnlyDifferences(null);
          }}
          clearLabel={selectedStatus || checking ? 'Clear filters' : 'Clear the search'}
        />
      ) : (
        failure !== 'card' && (
          <DataTable
            label="Payslips in this run"
            columns={columns}
            rows={rows}
            rowKey={slipKey}
            loading={slips.loading}
            failed={slipError !== null}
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
              mixed ? undefined : (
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
              )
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
