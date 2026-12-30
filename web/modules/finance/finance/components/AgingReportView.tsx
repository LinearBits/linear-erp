import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlertTriangleIcon,
  CalendarDaysIcon,
  ClockIcon,
  HourglassIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import { chromeText, cn, Field, Meter, TextInput } from '@linearbits/sdk/ui';
import { dayMediumLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { currencyMinorUnits, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as CompactLoadFailed, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpGrid, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { HeatmapGrid } from '@erp/components/charts/HeatmapGrid';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import {
  agingTotals,
  bucketLabels,
  halfMinorUnit,
  limitsFromBucketOrder,
  partyAging,
  readOpenItems,
  type AgingReportResponse,
  type OpenItemSide,
  type OpenItemsResponse,
  type PartyAging,
} from '../lib/aging';
import { financePath } from '../lib/links';
import { partyAgingColumns, partySortValue } from './openItemsColumns';
import { CELL } from './ReportParts';
import { useUrlParams } from './useUrlParams';

const COPY: Readonly<
  Record<
    OpenItemSide,
    {
      readonly title: string;
      readonly description: string;
      readonly party: string;
      readonly listPath: string;
      readonly fn: string;
      readonly empty: string;
    }
  >
> = {
  receivable: {
    title: 'Receivables aging',
    description:
      'What each customer owes on a day, split by how many days past due: invoices by due date, credits by their own date.',
    party: 'Customer',
    listPath: 'receivables',
    fn: 'getARAgingReport',
    empty: 'No customer owed anything on this day',
  },
  payable: {
    title: 'Payables aging',
    description:
      'What you owed each supplier on a day, split by how many days past due: bills by due date, credits by their own date.',
    party: 'Supplier',
    listPath: 'payables',
    fn: 'getAPAgingReport',
    empty: 'Nothing was owed to suppliers on this day',
  },
};

const BUCKET_TONE = (i: number) =>
  (i === 0 ? 'good' : i === 1 ? 'warn' : 'bad') as 'good' | 'warn' | 'bad';

/**
 * An aging report: the server's bucket totals (`getARAgingReport` /
 * `getAPAgingReport`) over the per-party split of the same open items
 * (`getOpenItems` as of the day), with a CSV of the table.
 */
export function AgingReportView({ side }: { readonly side: OpenItemSide }) {
  const copy = COPY[side];
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const settled = halfMinorUnit(decimals);
  const money = (value: number) => formatMoney(value, currency);
  const [params, setParam] = useUrlParams();
  const [pastDueOnly, setPastDueOnly] = useScreenPref<boolean>('pastDueOnly', false);
  const today = localIsoDay();
  const rawAsOf = params.get('as_of') ?? '';
  const asOf = isIsoDay(rawAsOf) && rawAsOf <= today ? rawAsOf : today;
  const sort = params.get('sort') ?? undefined;

  const report = useErpResource<AgingReportResponse>(`fn:${copy.fn}:${asOf}`, (signal) =>
    callErpFunction<AgingReportResponse>(copy.fn, { date_to: asOf }, signal),
  );
  const openItems = useErpResource<OpenItemsResponse>(`fn:getOpenItems:${side}:${asOf}`, (signal) =>
    callErpFunction<OpenItemsResponse>('getOpenItems', { side, as_of: asOf }, signal),
  );

  const limits = useMemo(
    () => limitsFromBucketOrder(report.data?.bucket_order),
    [report.data?.bucket_order],
  );
  const labels = bucketLabels(limits);
  const rows = useMemo(
    () => partyAging(readOpenItems(openItems.data), asOf, limits, decimals),
    [openItems.data, asOf, limits, decimals],
  );
  const shown = useMemo(
    () =>
      sortRowsBy(
        pastDueOnly ? rows.filter((row) => row.overdue >= settled) : rows,
        sort,
        partySortValue,
      ),
    [rows, pastDueOnly, sort, settled],
  );
  const totals = useMemo(() => agingTotals(rows, labels.length), [rows, labels.length]);
  const shownTotals = useMemo(
    () => (shown === rows ? totals : agingTotals(shown, labels.length)),
    [shown, rows, totals, labels.length],
  );
  // The server's own bucket totals, in column order; the per-party split adds up to them.
  const serverBuckets = useMemo(() => {
    const order = report.data?.bucket_order ?? [];
    const buckets = report.data?.buckets ?? {};
    return order.length === labels.length ? order.map((key) => Number(buckets[key]) || 0) : null;
  }, [report.data, labels.length]);
  const columnTotals = serverBuckets ?? totals.buckets;
  const outstanding = report.data?.total_outstanding ?? totals.total;
  const overdue = columnTotals.slice(1).reduce((sum, v) => sum + v, 0);
  const oldest = columnTotals[columnTotals.length - 1] ?? 0;
  const positive = columnTotals.map((v) => Math.max(0, v));
  const positiveTotal = positive.reduce((sum, v) => sum + v, 0);

  const columns = partyAgingColumns({ party: copy.party, labels, money, decimals });

  const loading = (report.loading && !report.data) || (openItems.loading && !openItems.data);
  const error = report.error ?? openItems.error;
  const reload = () => {
    report.reload();
    openItems.reload();
  };
  const openParty = (row: PartyAging) =>
    void navigate(financePath(copy.listPath, { party: row.partyId, view: 'items' }));
  const cursor = useListCursor(shown, (row) => row.partyId || 'none', { onOpen: openParty });

  return (
    <ErpPage
      icon={HourglassIcon}
      eyebrow="Finance"
      title={copy.title}
      description={copy.description}
      actions={
        <>
          <ButtonLink size="sm" variant="quiet" to={financePath(copy.listPath)}>
            {side === 'receivable' ? 'Accounts receivable' : 'Accounts payable'}
          </ButtonLink>
          <ReportCsvButton
            title={`${copy.title} ${asOf}`}
            header={[copy.party, ...labels, 'Total']}
            rows={() => [
              ...shown.map((r) => [
                r.partyName,
                ...r.buckets.map((v) => v.toFixed(decimals)),
                r.total.toFixed(decimals),
              ]),
              [
                'Total',
                ...shownTotals.buckets.map((v) => v.toFixed(decimals)),
                shownTotals.total.toFixed(decimals),
              ],
            ]}
            disabled={shown.length === 0}
          />
          <ScheduleReportLink report={side === 'receivable' ? 'ar_aging' : 'ap_aging'} />
          <RefreshButton
            loading={report.loading || openItems.loading}
            onClick={reload}
            updatedAt={[report.updatedAt, openItems.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label={`${copy.title} options`}
          align="end"
          start={
            <>
              <Field label="As of" dense className="w-40">
                <TextInput
                  type="date"
                  value={asOf}
                  max={today}
                  onChange={(e) =>
                    setParam({
                      as_of: e.target.value && e.target.value !== today ? e.target.value : '',
                    })
                  }
                />
              </Field>
              {report.data?.incomplete && (
                <p role="status" className={cn(chromeText.xs, 'mb-1.5 text-warn')}>
                  The server capped this report; some older items may be missing.
                </p>
              )}
            </>
          }
          end={
            <ErpSwitch
              className="mb-1"
              checked={pastDueOnly}
              onChange={setPastDueOnly}
              label={`Only ${copy.party.toLowerCase()}s with something past due`}
            />
          }
        />

        {loading ? (
          <KpiStripSkeleton count={5} />
        ) : (
          <KpiRow label={`${copy.title} summary`} busy={report.loading || openItems.loading}>
            <StatTile
              icon={WalletIcon}
              label="Outstanding"
              value={money(outstanding)}
              hint={dayMediumLabel(asOf)}
            />
            <StatTile
              icon={ClockIcon}
              label="Not yet due"
              value={money(columnTotals[0] ?? 0)}
              tone="good"
            />
            <StatTile
              icon={AlertTriangleIcon}
              label="Past due"
              value={money(overdue)}
              tone={overdue >= settled ? 'bad' : 'neutral'}
              hint={
                outstanding > 0
                  ? `${formatPercent((overdue / outstanding) * 100, 0)} of the total`
                  : undefined
              }
            />
            <StatTile
              icon={CalendarDaysIcon}
              label={`Over ${limits[limits.length - 1] ?? 90} days`}
              value={money(oldest)}
              tone={oldest >= settled ? 'bad' : 'neutral'}
            />
            <StatTile icon={UsersIcon} label={`${copy.party}s`} value={formatCount(rows.length)} />
          </KpiRow>
        )}

        {error && !report.data && !openItems.data ? (
          <LoadFailed
            title={`Could not load the ${copy.title.toLowerCase()}`}
            error={error}
            onRetry={reload}
          />
        ) : (
          <>
            {!loading && positiveTotal > 0 && (
              <ErpSection title="Where the balance sits" padded resetKeys={[asOf]}>
                <ErpGrid as="ul" min="9rem" label="Balance by days past due">
                  {labels.map((label, i) => (
                    <li key={label} className="flex min-w-0 flex-col gap-1">
                      <span
                        className={cn(
                          chromeText.xs,
                          'flex items-baseline justify-between gap-2 text-ink3',
                        )}
                      >
                        <span>{label === 'Current' ? 'Not yet due' : `${label} days`}</span>
                        <span className="tabular-nums">
                          {formatPercent(((positive[i] ?? 0) / positiveTotal) * 100, 0)}
                        </span>
                      </span>
                      <span className={cn(chromeText.sm, 'font-semibold tabular-nums text-ink')}>
                        {money(columnTotals[i] ?? 0)}
                      </span>
                      <Meter
                        value={positive[i] ?? 0}
                        max={positiveTotal}
                        tone={BUCKET_TONE(i)}
                        height={5}
                        label={`${label}: ${money(columnTotals[i] ?? 0)}`}
                      />
                    </li>
                  ))}
                </ErpGrid>
              </ErpSection>
            )}
            {error && (
              <CompactLoadFailed quiet what="part of the report" error={error} onRetry={reload} />
            )}
            {shown.length > 0 && (
              <ErpSection
                title="Aging heatmap"
                description="Top open balances concentrated by overdue bucket. Select any cell to inspect that party."
                padded
                defaultCollapsed={shown.length > 20}
              >
                <HeatmapGrid
                  title={`${copy.title} intensity`}
                  columns={labels}
                  tone={side === 'receivable' ? 'warn' : 'bad'}
                  rows={shown.slice(0, 12).map((row) => ({
                    id: row.partyId || 'none',
                    label: row.partyName,
                    values: row.buckets,
                  }))}
                  formatValue={money}
                  onSelectCell={(partyId) => {
                    const target = shown.find((r) => (r.partyId || 'none') === partyId);
                    if (target) openParty(target);
                  }}
                />
              </ErpSection>
            )}
            <ErpSection
              id="by-party"
              title={`By ${copy.party.toLowerCase()}`}
              count={openItems.data ? shown.length : undefined}
              description="Open a row for that party's open items."
              landmark
              resetKeys={[asOf]}
            >
              <DataTable
                label={`${copy.title} by ${copy.party.toLowerCase()}`}
                columns={columns}
                rows={shown}
                rowKey={(row) => row.partyId || 'none'}
                loading={openItems.loading}
                failed={openItems.error !== null}
                sort={sort}
                onSort={(next) => setParam({ sort: next ?? '' })}
                activeKey={cursor.activeKey}
                onRowActivate={openParty}
                empty={
                  pastDueOnly && rows.length > 0
                    ? noMatchesEmpty({
                        title: 'Nothing is past due',
                        hint: 'Turn off the past-due filter to see every balance.',
                        onClear: () => setPastDueOnly(false),
                        clearLabel: 'Show every balance',
                      })
                    : {
                        icon: <UsersIcon />,
                        title: copy.empty,
                        hint: 'Pick another day, or check back once documents are issued.',
                      }
                }
                footer={
                  <tr>
                    <th scope="row" className={cn(CELL, 'text-start')}>
                      Total
                    </th>
                    {shownTotals.buckets.map((value, i) => (
                      <td key={labels[i]} className={cn(CELL, 'erp-num')}>
                        {money(value)}
                      </td>
                    ))}
                    <td className={cn(CELL, 'erp-num font-semibold')}>
                      {money(shownTotals.total)}
                    </td>
                  </tr>
                }
              />
            </ErpSection>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
