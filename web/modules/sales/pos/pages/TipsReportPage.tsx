import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { CoinsIcon, HandCoinsIcon, UsersIcon, WalletIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Skeleton,
  TextInput,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayMediumLabel, dayRangeLabel, isIsoDay, isoDayOf } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import {
  KpiStrip,
  KpiStripSkeleton,
  LoadFailed as RefreshFailed,
  StatusChip,
} from '@erp/components/CommerceBlocks';
import { LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { businessDay } from '../lib/endOfDay';
import { loadPages, READ_PAGE, READ_PAGES } from '../lib/loadPages';
import { DEFAULT_SPAN, SPAN_VALUES, SPANS, type Span } from '../lib/queryParams';
import { paymentLabel } from '../lib/tender';
import { sortValues } from '../lib/tableSort';
import { isVoidedTip, summarizeTips, tipCurrency, tipsByEmployee } from '../lib/tipsReport';

type Paid = 'all' | 'unpaid' | 'paid';
const PAID: readonly Paid[] = ['all', 'unpaid', 'paid'];
const EMPLOYEE_REF: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
];

const STATUS = {
  unpaid: { value: 'unpaid', label: 'Owed', tone: 'warn' as const },
  paid: { value: 'paid', label: 'Paid out', tone: 'good' as const },
};

const statusOf = (entry: ErpRecord) =>
  String(entry['status'] ?? '').toLowerCase() === 'paid' ? STATUS.paid : STATUS.unpaid;
const methodOf = (entry: ErpRecord) =>
  String(entry['payment_method'] ?? '')
    .trim()
    .toLowerCase();

const SORT_BY: Readonly<Record<string, (row: ErpRecord) => number | string | null>> = {
  tip_date: (r) => isoDayOf(r['tip_date']),
  amount: (r) => Number(r['amount']) || 0,
};
const SORTS = sortValues(Object.keys(SORT_BY));

/**
 * `/erp/pos/tips`: tips earned at the till over a window (linear-erp
 * `TipsReport`), what each employee earned, and what is still owed to them.
 * Tips on voided sales went back with the sale and are left out.
 */
export default function TipsReportPage() {
  const navigate = useNavigate();
  const currency = useErpCurrency() ?? '';
  const zone = useErpCompany()?.timezone;
  const [span, setSpan] = useQueryParam<Span>('span', DEFAULT_SPAN, { allowed: SPAN_VALUES });
  const [paid, setPaid] = useQueryParam<Paid>('paid', 'all', { allowed: PAID });
  const [employeeId, setEmployee] = useQueryParam('employee', '');
  const [through, setThrough] = useQueryParam('through', '');
  const [method, setMethod] = useQueryParam('method', '');
  const [code, setCode] = useQueryParam('currency', '');
  const [sort, setSort] = useQueryParam('sort', '', { allowed: SORTS });
  const today = businessDay(new Date(), zone);
  const end = isIsoDay(through) && through <= today ? through : today;
  const from = addDays(end, -(Number(span) - 1));

  const tips = useErpResource(`entity:TipEntry:report:${from}:${end}:${employeeId}`, (signal) =>
    loadPages(
      'TipEntry',
      {
        filter: {
          voided: false,
          tip_date: { $gte: from, $lte: end },
          ...(employeeId ? { employee_id: employeeId } : {}),
        },
        sort: '-created_at',
        fields: [
          'id',
          'employee_id',
          'amount',
          'currency',
          'payment_method',
          'tip_date',
          'status',
          'voided',
          'paid_at',
          'sale_id',
        ],
      },
      signal,
    ),
  );
  const entries = useMemo(
    () => (tips.data?.rows ?? []).filter((t) => !isVoidedTip(t)),
    [tips.data],
  );
  const methods = [...new Set(entries.map(methodOf).filter(Boolean))];
  const currencies = [
    ...new Set(entries.map((entry) => tipCurrency(entry, currency)).filter(Boolean)),
  ];
  const earned = useMemo(
    () =>
      entries.filter(
        (entry) =>
          (!method || methodOf(entry) === method) &&
          (!code || tipCurrency(entry, currency) === code),
      ),
    [entries, method, currency, code],
  );
  const summary = useMemo(() => summarizeTips(earned, currency), [earned, currency]);
  const lead = summary.currencies[0];
  const ranking = useMemo(
    () => (lead ? tipsByEmployee(earned, lead.currency, currency) : []),
    [earned, lead, currency],
  );
  const shown = useMemo(() => {
    const filtered = paid === 'all' ? earned : earned.filter((t) => statusOf(t).value === paid);
    const ordered = sortRowsBy(filtered, sort, SORT_BY);
    if (sort !== 'amount' && sort !== '-amount') return ordered;
    // Stable sorting keeps the requested amount order within each currency.
    return sortRowsBy(ordered, 'currency', (row) => tipCurrency(row, currency));
  }, [earned, paid, sort, currency]);
  const filtered = paid !== 'all' || Boolean(employeeId || method || code);
  const clearFilters = () => {
    setPaid(null, { resets: ['employee', 'method', 'currency'] });
  };
  const shownTotal = useMemo(() => summarizeTips(shown, currency).currencies, [shown, currency]);
  const openTip = (r: ErpRecord) => {
    void navigate(
      `${erpModulePath('tips', 'entries')}?record=${encodeURIComponent(String(r.id ?? ''))}`,
    );
  };
  const keyOf = (r: ErpRecord, i = 0) => String(r.id ?? i);
  const cursor = useListCursor(shown, keyOf, { onOpen: openTip });
  const names = useRefLabels(EMPLOYEE_REF, earned);
  const nameOf = (id: unknown) => names.get(String(id ?? '')) ?? 'Employee';
  const money = (value: number, code?: string) => formatMoney(value, code || currency || undefined);
  const joined = (key: 'total' | 'unpaid' | 'paid' | 'perEmployee') =>
    summary.currencies.length
      ? summary.currencies.map((c) => money(c[key], c.currency)).join(' · ')
      : money(0);
  const rankMax = ranking[0]?.total ?? 0;

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'employee',
      header: 'Employee',
      render: (r) => {
        const id = String(r['employee_id'] ?? '');
        return id && !employeeId ? (
          <button
            type="button"
            tabIndex={0}
            className="text-[var(--eh-ink)] hover:underline"
            aria-label={`Show tips for ${nameOf(id)}`}
            onClick={(event) => {
              event.stopPropagation();
              setEmployee(id, { push: true });
            }}
          >
            {nameOf(id)}
          </button>
        ) : (
          <span className="text-ink">{nameOf(id)}</span>
        );
      },
    },
    {
      key: 'tip_date',
      header: 'Date',
      sortable: true,
      render: (r) => dayMediumLabel(isoDayOf(r['tip_date']) ?? '') || '—',
    },
    {
      key: 'payment_method',
      header: 'Taken in',
      render: (r) => (r['payment_method'] ? paymentLabel(String(r['payment_method'])) : '—'),
    },
    {
      key: 'amount',
      header: 'Tip',
      align: 'right',
      sortable: true,
      render: (r) => money(Number(r['amount']) || 0, tipCurrency(r, currency)),
    },
    { key: 'status', header: 'Status', render: (r) => <StatusChip option={statusOf(r)} /> },
  ];

  const paidCounts = useMemo(() => {
    const unpaid = earned.filter((t) => statusOf(t).value === 'unpaid').length;
    return { all: earned.length, unpaid, paid: earned.length - unpaid };
  }, [earned]);

  return (
    <ErpPage
      size="large"
      icon={CoinsIcon}
      eyebrow="Point of sale"
      title="Tips report"
      description="Tips taken at the till, by employee, and what is still owed to each. Tips on voided sales are left out."
      actions={
        <>
          <ReportCsvButton
            title="Tips report"
            label="Export"
            disabled={shown.length === 0 || tips.loading || Boolean(tips.lastError)}
            header={['Employee', 'Date', 'Taken in', 'Tip', 'Currency', 'Status']}
            rows={() =>
              shown.map((r) => [
                nameOf(r['employee_id']),
                String(r['tip_date'] ?? '').slice(0, 10),
                String(r['payment_method'] ?? ''),
                Number(r['amount']) || 0,
                tipCurrency(r, currency),
                statusOf(r).label,
              ])
            }
          />
          <RefreshButton loading={tips.loading} onClick={tips.reload} updatedAt={tips.updatedAt} />
        </>
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Tips filters"
          align="end"
          start={
            <>
              <Segments<Span> label="Window" value={span} onChange={setSpan} options={SPANS} />
              <Field label="Through" dense className="w-44">
                <TextInput
                  type="date"
                  max={today}
                  value={end}
                  onChange={(event) => {
                    const next = event.target.value;
                    if (!next || next === today) setThrough(null);
                    else if (isIsoDay(next) && next <= today) setThrough(next);
                  }}
                />
              </Field>
              {end !== today && (
                <Btn size="xs" variant="quiet" onClick={() => setThrough(null)}>
                  Today
                </Btn>
              )}
              <Field label="Employee" dense className="w-56">
                <RefPicker
                  entity="Employee"
                  name="employee"
                  label="Employee"
                  value={employeeId}
                  onChange={(id) => setEmployee(id)}
                  placeholder="Everyone"
                  allowCreate={false}
                />
              </Field>
              {employeeId && (
                <Btn size="xs" variant="quiet" onClick={() => setEmployee(null)}>
                  Everyone
                </Btn>
              )}
            </>
          }
          end={
            <span className={cn(chromeText.xs, 'pb-1.5 text-ink3')}>
              {dayRangeLabel(from, end)}
            </span>
          }
        />

        {tips.data && tips.lastError && (
          <RefreshFailed
            quiet
            what="the latest tips"
            error={tips.lastError}
            onRetry={tips.reload}
          />
        )}
        {tips.error && !tips.data ? (
          <LoadFailed title="Could not load tips." error={tips.error} onRetry={tips.reload} />
        ) : !tips.data ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <KpiStrip label="Tip figures" busy={tips.loading}>
            <StatTile
              label="Tips earned"
              value={joined('total')}
              hint={
                tips.data.capped
                  ? `Latest ${countOf(READ_PAGE * READ_PAGES, 'tip')}`
                  : countOf(summary.entries, 'tip')
              }
              icon={CoinsIcon}
              tone="good"
            />
            <StatTile
              label="Still owed"
              value={joined('unpaid')}
              icon={HandCoinsIcon}
              tone={summary.currencies.some((c) => c.unpaid > 0) ? 'warn' : 'neutral'}
              to={erpModulePath('tips', 'entries')}
            />
            <StatTile label="Paid out" value={joined('paid')} icon={WalletIcon} />
            <StatTile
              label="Employees"
              value={formatCount(summary.employees)}
              hint={`${joined('perEmployee')} each on average`}
              icon={UsersIcon}
            />
          </KpiStrip>
        )}

        <SplitView
          inspectorTitle={
            lead && summary.currencies.length > 1 ? `By employee · ${lead.currency}` : 'By employee'
          }
          prefKey="by-employee"
          inspectorResetKeys={[span, end, employeeId, method, code]}
          inspector={
            <div className="p-[var(--erp-panel-pad,0.75rem)]">
              {tips.loading && !tips.data ? (
                <Skeleton className="h-24 w-full" ariaLabel="Loading tips by employee" />
              ) : tips.error && !tips.data ? (
                <LoadFailed
                  bare
                  quiet
                  title="Could not load tips by employee."
                  onRetry={tips.reload}
                />
              ) : ranking.length === 0 ? (
                <EmptyState
                  className="py-4"
                  icon={<UsersIcon />}
                  title={filtered ? 'No matching tips' : 'No tips in this window'}
                  hint={
                    filtered
                      ? 'Change the filters to see more tips.'
                      : 'Widen the window to see earlier tips.'
                  }
                />
              ) : (
                <BreakdownList
                  label="Tips per employee"
                  tone="good"
                  rows={ranking.map((row) => ({
                    key: row.employeeId || 'none',
                    name: nameOf(row.employeeId),
                    value: money(row.total, lead?.currency),
                    detail: `${countOf(row.count, 'tip')}${row.unpaid > 0 ? ` · ${money(row.unpaid, lead?.currency)} owed` : ''}`,
                    share: rankMax > 0 ? row.total / rankMax : 0,
                  }))}
                />
              )}
            </div>
          }
        >
          <ErpStack tight className="min-w-0">
            <ErpToolbar
              label="Tip entry filters"
              print="params"
              sticky
              start={
                <>
                  <Segments<Paid>
                    label="Payout"
                    value={paid}
                    onChange={setPaid}
                    options={[
                      { value: 'all', label: 'All', count: tips.data ? paidCounts.all : undefined },
                      {
                        value: 'unpaid',
                        label: 'Owed',
                        tone: 'warn',
                        count: tips.data ? paidCounts.unpaid : undefined,
                      },
                      {
                        value: 'paid',
                        label: 'Paid out',
                        tone: 'good',
                        count: tips.data ? paidCounts.paid : undefined,
                      },
                    ]}
                  />
                  {(methods.length > 1 || method) && (
                    <select
                      aria-label="Payment method"
                      value={method}
                      className={cn(INPUT_CLS, 'w-auto max-w-full')}
                      onChange={(event) => setMethod(event.target.value)}
                    >
                      <option value="">All payment methods</option>
                      {methods.map((value) => (
                        <option key={value} value={value}>
                          {paymentLabel(value)}
                        </option>
                      ))}
                    </select>
                  )}
                  {(currencies.length > 1 || code) && (
                    <select
                      aria-label="Tip currency"
                      value={code}
                      className={cn(INPUT_CLS, 'w-auto max-w-full')}
                      onChange={(event) => setCode(event.target.value)}
                    >
                      <option value="">All currencies</option>
                      {currencies.map((value) => (
                        <option key={value} value={value}>
                          {value}
                        </option>
                      ))}
                    </select>
                  )}
                  {filtered && shown.length > 0 && (
                    <Btn size="xs" variant="quiet" onClick={clearFilters}>
                      Clear filters
                    </Btn>
                  )}
                </>
              }
            />
            <ErpSection
              id="tip-entries"
              title="Tip entries"
              description={
                summary.currencies.length > 1 && (sort === 'amount' || sort === '-amount')
                  ? 'Amounts sorted within each currency'
                  : undefined
              }
              icon={CoinsIcon}
              count={tips.data ? shown.length : undefined}
              landmark
              resetKeys={[span, end, paid, employeeId, sort, method, code]}
            >
              <DataTable
                label="Tip entries"
                columns={columns}
                rows={shown}
                rowKey={keyOf}
                loading={tips.loading}
                failed={tips.error !== null}
                sort={sort || undefined}
                onSort={(next) => setSort(next ?? null)}
                activeKey={cursor.activeKey}
                onRowActivate={openTip}
                footer={
                  shown.length > 1 ? (
                    <tr>
                      <th scope="row" colSpan={3} className="text-start font-medium">
                        {countOf(shown.length, 'tip')}
                      </th>
                      <td className="erp-num">
                        {shownTotal.map((group) => money(group.total, group.currency)).join(' · ')}
                      </td>
                      <td />
                    </tr>
                  ) : undefined
                }
                empty={
                  filtered
                    ? noMatchesEmpty({
                        hint: 'Try another employee, payment method, currency or payout status.',
                        onClear: clearFilters,
                      })
                    : {
                        icon: <CoinsIcon />,
                        title: 'No tips here',
                        hint: 'A tip added at checkout is booked to the cashier who rang up the sale.',
                      }
                }
              />
            </ErpSection>
          </ErpStack>
        </SplitView>
      </ErpStack>
    </ErpPage>
  );
}
