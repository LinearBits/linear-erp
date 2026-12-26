import { useMemo } from 'react';
import { ArrowDownLeftIcon, ArrowUpRightIcon, ListOrderedIcon, ScaleIcon } from 'lucide-react';
import { Chip, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { isIsoDay, localIsoDay } from '@erp/kit/days';
import { humanize } from '@erp/kit/entity';
import { currencyMinorUnits, formatCount, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { KpiStripSkeleton, LoadFailed as CompactLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ScheduleReportLink } from '@erp/components/ScheduleReportLink';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { rangeTitle, yearStart } from '../lib/periods';
import type { TrialBalance, TrialBalanceRow } from '../lib/statements';
import { BalanceChip, CELL } from '../components/ReportParts';
import { useStatement } from '../components/useStatement';

const SORT_VALUES = {
  account_code: (row: TrialBalanceRow) => row.account_code,
  account_name: (row: TrialBalanceRow) => row.account_name,
  account_type: (row: TrialBalanceRow) => row.account_type,
  debit_balance: (row: TrialBalanceRow) => row.debit_balance,
  credit_balance: (row: TrialBalanceRow) => row.credit_balance,
};

/**
 * Trial balance: every account's posted balance between two dates, debits
 * beside credits. The two totals agree when the books balance. The dates and
 * the sort live in the URL (`?from=&to=&sort=`); an empty `from` reads from
 * the first posting, and a missing one from the start of the `to` year. A
 * date change writes both dates, so an edited end keeps the start it showed.
 */
export default function TrialBalancePage() {
  const currency = useErpCurrency();
  const decimals = currencyMinorUnits(currency);
  const money = (value: number) => formatMoney(value, currency);
  const today = localIsoDay();
  const [rawTo, setTo] = useQueryParam<string>('to', today, { keepEmpty: true, pin: true });
  const to = rawTo === '' || isIsoDay(rawTo) ? rawTo : today;
  const fromFallback = yearStart(to || today);
  const [rawFrom, setFrom] = useQueryParam<string>('from', fromFallback, {
    keepEmpty: true,
    pin: true,
  });
  const [sort, setSort] = useQueryParam('sort', '');
  const from = rawFrom === '' || isIsoDay(rawFrom) ? rawFrom : fromFallback;
  const setDates = (next: { readonly from?: string; readonly to?: string }) => {
    setFrom(next.from ?? from);
    setTo(next.to ?? to);
  };
  const rangeError = from && to && from > to ? 'The start is after the end.' : null;

  const report = useStatement<TrialBalance>(
    'getTrialBalance',
    rangeError || !to ? null : { from, to },
  );
  const totals = report.data;
  const accounts = useMemo(
    () => sortRowsBy(totals?.rows ?? [], sort, SORT_VALUES),
    [totals?.rows, sort],
  );
  const accountCount = totals?.rows?.length ?? 0;

  const columns = useMemo<DataTableColumn<TrialBalanceRow>[]>(() => {
    const amount = (value: number) =>
      value ? formatMoney(value, currency) : <span className="text-ink3">—</span>;
    return [
      {
        key: 'account_code',
        header: 'Code',
        sortable: true,
        render: (row) => <span className="font-mono text-ink3">{row.account_code}</span>,
      },
      {
        key: 'account_name',
        header: 'Account',
        sortable: true,
        render: (row) => <span className="text-ink">{row.account_name}</span>,
      },
      {
        key: 'account_type',
        header: 'Type',
        sortable: true,
        render: (row) => <Chip icon={null}>{humanize(row.account_type)}</Chip>,
      },
      {
        key: 'debit_balance',
        header: 'Debit',
        align: 'right',
        sortable: true,
        render: (row) => amount(row.debit_balance),
      },
      {
        key: 'credit_balance',
        header: 'Credit',
        align: 'right',
        sortable: true,
        render: (row) => amount(row.credit_balance),
      },
    ];
  }, [currency]);

  return (
    <ErpPage
      size="large"
      icon={ScaleIcon}
      eyebrow="Finance"
      title="Trial balance"
      description="Every account's posted balance between two dates. Debits and credits agree when the books balance."
      actions={
        <>
          <ReportCsvButton
            title={['Trial balance', from || (to && 'through'), to].filter(Boolean).join(' ')}
            header={['Code', 'Account', 'Type', 'Debit', 'Credit']}
            rows={() => [
              ...accounts.map((row) => [
                row.account_code,
                row.account_name,
                row.account_type,
                row.debit_balance ? row.debit_balance.toFixed(decimals) : '',
                row.credit_balance ? row.credit_balance.toFixed(decimals) : '',
              ]),
              ...(totals && accountCount > 0
                ? [
                    [
                      '',
                      'Total',
                      '',
                      totals.total_debit.toFixed(decimals),
                      totals.total_credit.toFixed(decimals),
                    ],
                  ]
                : []),
            ]}
            disabled={accountCount === 0}
          />
          <ScheduleReportLink report="trial_balance" />
          <RefreshButton
            loading={report.loading}
            onClick={report.reload}
            updatedAt={report.updatedAt ?? null}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Trial balance dates"
          align="end"
          sticky
          start={
            <>
              <Field
                label="From"
                className="w-44"
                hint={from ? undefined : 'Empty reads from the first posting.'}
              >
                <TextInput
                  type="date"
                  value={from}
                  max={to || undefined}
                  onChange={(e) => setDates({ from: e.target.value })}
                />
              </Field>
              <Field label="To" className="w-44" error={rangeError ?? undefined} required>
                <TextInput
                  type="date"
                  value={to}
                  min={from || undefined}
                  onChange={(e) => setDates({ to: e.target.value })}
                  required
                />
              </Field>
            </>
          }
          end={
            totals && !report.error ? (
              <span className="mb-1.5">
                <BalanceChip
                  balanced={totals.is_balanced}
                  outBy={money(Math.abs(totals.difference))}
                />
              </span>
            ) : undefined
          }
        />

        {report.loading && !totals ? (
          <KpiStripSkeleton count={4} />
        ) : (
          totals && (
            <KpiRow label="Trial balance totals" busy={report.loading} live>
              <StatTile
                icon={ArrowDownLeftIcon}
                label="Total debits"
                value={money(totals.total_debit)}
              />
              <StatTile
                icon={ArrowUpRightIcon}
                label="Total credits"
                value={money(totals.total_credit)}
              />
              <StatTile
                icon={ScaleIcon}
                label="Difference"
                value={money(totals.difference)}
                tone={totals.is_balanced ? 'neutral' : 'bad'}
              />
              <StatTile icon={ListOrderedIcon} label="Accounts" value={formatCount(accountCount)} />
            </KpiRow>
          )
        )}

        {report.error && totals && (
          <CompactLoadFailed
            quiet
            what="the trial balance"
            error={report.error}
            onRetry={report.reload}
          />
        )}

        {report.error && !totals ? (
          <LoadFailed
            title="Could not load the trial balance"
            error={report.error}
            onRetry={report.reload}
          />
        ) : (
          <ErpSection
            id="accounts"
            title="Accounts"
            count={totals ? accountCount : undefined}
            description={rangeError ? undefined : rangeTitle(from, to) || undefined}
            landmark
            resetKeys={[from, to]}
          >
            <DataTable
              label="Trial balance"
              columns={columns}
              rows={accounts}
              rowKey={(row) => row.account_id}
              loading={report.loading}
              failed={report.error !== null}
              sort={sort || undefined}
              onSort={(next) => setSort(next ?? null)}
              empty={{
                icon: <ScaleIcon />,
                title: rangeError
                  ? 'Pick a start on or before the end'
                  : 'No postings in these dates',
                hint: 'Accounts appear once journals inside the dates are posted.',
              }}
              footer={
                totals && accountCount > 0 ? (
                  <tr>
                    <th scope="row" colSpan={3} className={cn(CELL, 'text-start')}>
                      Total
                    </th>
                    <td className={cn(CELL, 'erp-num font-semibold')}>
                      {money(totals.total_debit)}
                    </td>
                    <td className={cn(CELL, 'erp-num font-semibold')}>
                      {money(totals.total_credit)}
                    </td>
                  </tr>
                ) : undefined
              }
            />
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
