import { useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ScaleIcon } from 'lucide-react';
import { chromeText, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayMediumLabel, dayRangeLabel, isIsoDay } from '@erp/kit/days';
import { matchTerms } from '@erp/kit/termSearch';
import type { ErpEntityField } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import {
  KpiStripSkeleton,
  LoadFailed as RefreshFailed,
  StatusChip,
} from '@erp/components/CommerceBlocks';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ReconciliationFigures } from '../components/ReconciliationFigures';
import { businessDay } from '../lib/endOfDay';
import { loadPages } from '../lib/loadPages';
import {
  matchesFilter,
  reconRow,
  summarizeRecon,
  type ReconFilter,
  type ReconRow,
} from '../lib/reconciliation';
import { DEFAULT_SPAN, SPAN_VALUES, SPANS, type Span } from '../lib/queryParams';
import { sortValues } from '../lib/tableSort';
import { useRegisters } from '../lib/usePos';

const FILTERS: readonly { readonly value: ReconFilter; readonly label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'matched', label: 'Balanced' },
  { value: 'short', label: 'Short' },
  { value: 'over', label: 'Over' },
  { value: 'uncounted', label: 'Not counted' },
];
const REGISTER_REF: readonly ErpEntityField[] = [
  { key: 'register_id', label: 'Register', type: 'ref', refEntity: 'Register' },
];
const SORT_BY: Readonly<Record<string, (row: ReconRow) => number | string | null>> = {
  day: (r) => r.day || null,
  sales: (r) => r.sales,
  expected: (r) => r.expected,
  counted: (r) => r.counted,
  variance: (r) => r.variance,
};
const SORTS = sortValues(Object.keys(SORT_BY));
const FILTER_VALUES: readonly ReconFilter[] = FILTERS.map((f) => f.value);

function outcome(row: ReconRow) {
  if (row.status === 'uncounted')
    return { value: 'uncounted', label: 'Not counted', tone: 'warn' as const };
  if (row.status === 'matched')
    return { value: 'matched', label: 'Balanced', tone: 'good' as const };
  return (row.variance ?? 0) < 0
    ? { value: 'short', label: 'Short', tone: 'bad' as const }
    : { value: 'over', label: 'Over', tone: 'accent' as const };
}

/**
 * `/erp/pos/reconciliation`: every till close's drawer count against what
 * the server expected (linear-erp `PosReconciliationHistory`), from the
 * end-of-day snapshots, with the shortfalls and overages over a window.
 */
export default function ReconciliationPage() {
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const zone = useErpCompany()?.timezone;
  const [span, setSpan] = useQueryParam<Span>('span', DEFAULT_SPAN, { allowed: SPAN_VALUES });
  const [filter, setFilter] = useQueryParam<ReconFilter>('outcome', 'all', {
    allowed: FILTER_VALUES,
  });
  const [registerId, setRegister] = useQueryParam('register', '');
  const [sort, setSort] = useQueryParam('sort', '', { allowed: SORTS });
  const [query, setQuery] = useQueryText('q');
  const [end, setEnd] = useQueryParam('end', '');
  const currentDay = businessDay(new Date(), zone);
  const today = isIsoDay(end) && end <= currentDay ? end : currentDay;
  const from = addDays(today, -(Number(span) - 1));
  const registers = useRegisters();
  const money = (value: number | null) => (value === null ? '—' : formatMoney(value, currency));

  const snapshots = useErpResource(`entity:EndOfDaySnapshot:recon:${from}:${today}`, (signal) =>
    loadPages(
      'EndOfDaySnapshot',
      {
        filter: { snapshot_date: { $gte: from, $lte: today } },
        sort: '-snapshot_date',
        fields: [
          'id',
          'snapshot_date',
          'session_id',
          'register_id',
          'total_sales',
          'total_refunds',
          'total_cash',
          'total_card',
          'raw_payload',
          'created_at',
        ],
      },
      signal,
    ),
  );
  const all = useMemo(
    () => (snapshots.data?.rows ?? []).map((s) => reconRow(s, currency)),
    [snapshots.data, currency],
  );
  const inRegister = useMemo(
    () => (registerId ? all.filter((r) => r.registerId === registerId) : all),
    [all, registerId],
  );
  const unnamed = useMemo(
    () => inRegister.filter((r) => !r.registerName).map((r) => ({ register_id: r.registerId })),
    [inRegister],
  );
  const registerNames = useRefLabels(REGISTER_REF, unnamed);
  const matching = useMemo(() => {
    const matches = matchTerms(query);
    return inRegister.filter((row) =>
      matches(
        row.sessionNumber,
        row.cashierName,
        row.registerName || registerNames.get(row.registerId) || '',
      ),
    );
  }, [inRegister, query, registerNames]);
  const shown = useMemo(
    () =>
      sortRowsBy(
        matching.filter((r) => matchesFilter(r, filter)),
        sort,
        SORT_BY,
      ),
    [matching, filter, sort],
  );
  const filtered = filter !== 'all' || registerId !== '' || Boolean(query.trim());
  const openClose = (r: ReconRow) => {
    if (r.sessionId) {
      void navigate(
        `${erpModulePath('pos', 'sessions')}?record=${encodeURIComponent(r.sessionId)}`,
      );
    }
  };
  const keyOf = (r: ReconRow, i = 0) => r.id || String(i);
  const cursor = useListCursor(shown, keyOf, { onOpen: openClose });
  const summary = useMemo(() => summarizeRecon(matching), [matching]);
  const registerOf = (row: ReconRow) =>
    row.registerName || registerNames.get(row.registerId) || '—';

  const columns: DataTableColumn<ReconRow>[] = [
    {
      key: 'day',
      header: 'Day',
      sortable: true,
      render: (r) =>
        isIsoDay(r.day) ? (
          <Link
            className="text-accent hover:underline"
            to={`${erpModulePath('pos', 'end-of-day')}?${new URLSearchParams({ day: r.day, register: r.registerId })}`}
            onClick={(event) => event.stopPropagation()}
            aria-label={`End of day for ${dayMediumLabel(r.day)}`}
          >
            {dayMediumLabel(r.day)}
          </Link>
        ) : (
          '—'
        ),
    },
    { key: 'register', header: 'Register', render: (r) => registerOf(r) },
    {
      key: 'session',
      header: 'Session',
      render: (r) => <span className="font-mono">{r.sessionNumber || '—'}</span>,
    },
    { key: 'cashier', header: 'Cashier', render: (r) => r.cashierName || '—' },
    {
      key: 'sales',
      header: 'Sales',
      align: 'right',
      sortable: true,
      render: (r) => money(r.sales),
    },
    {
      key: 'expected',
      header: 'Expected cash',
      align: 'right',
      sortable: true,
      render: (r) => money(r.expected),
    },
    {
      key: 'counted',
      header: 'Counted',
      align: 'right',
      sortable: true,
      render: (r) => money(r.counted),
    },
    {
      key: 'variance',
      header: 'Difference',
      align: 'right',
      sortable: true,
      render: (r) =>
        r.variance === null ? (
          <span className="text-ink3">—</span>
        ) : (
          <span
            className={cn(
              'font-medium',
              r.status === 'matched' ? 'text-good' : r.variance < 0 ? 'text-bad' : 'text-warn',
            )}
          >
            {`${r.variance > 0 ? '+' : ''}${money(r.variance)}`}
          </span>
        ),
    },
    { key: 'outcome', header: 'Outcome', render: (r) => <StatusChip option={outcome(r)} /> },
  ];

  const footTotals = useMemo(
    () =>
      shown.reduce(
        (sum, r) => ({ sales: sum.sales + r.sales, variance: sum.variance + (r.variance ?? 0) }),
        { sales: 0, variance: 0 },
      ),
    [shown],
  );
  const outcomeOptions = useMemo(
    () =>
      FILTERS.map((f) => ({
        ...f,
        count: matching.filter((r) => matchesFilter(r, f.value)).length,
      })),
    [matching],
  );

  return (
    <ErpPage
      size="large"
      icon={ScaleIcon}
      eyebrow="Point of sale"
      title="Reconciliation history"
      description="Each till close: the cash the server expected in the drawer, what was counted, and the difference. A close without a count is never read as a count of zero."
      actions={
        <>
          <ReportCsvButton
            title="Till reconciliation"
            label="Export"
            disabled={shown.length === 0 || snapshots.loading || Boolean(snapshots.lastError)}
            header={[
              'Day',
              'Register',
              'Session',
              'Cashier',
              'Sales',
              'Expected cash',
              'Counted',
              'Difference',
              'Outcome',
            ]}
            rows={() =>
              shown.map((r) => [
                r.day,
                registerOf(r),
                r.sessionNumber || r.sessionId,
                r.cashierName,
                r.sales,
                r.expected,
                r.counted,
                r.variance,
                outcome(r).label,
              ])
            }
          />
          <RecordAutomationBar entity="CashierSession" />
          <RefreshButton
            loading={snapshots.loading}
            onClick={snapshots.reload}
            updatedAt={snapshots.updatedAt}
          />
        </>
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Reconciliation filters"
          align="end"
          start={
            <>
              <Segments<Span> label="Window" value={span} onChange={setSpan} options={SPANS} />
              <Field label="Through" dense className="w-44">
                <TextInput
                  type="date"
                  max={currentDay}
                  value={today}
                  onChange={(event) => {
                    if (!event.target.value || isIsoDay(event.target.value))
                      setEnd(event.target.value || null);
                  }}
                />
              </Field>
              <Field label="Register" dense className="w-48">
                <select
                  className={INPUT_CLS}
                  value={registerId}
                  onChange={(e) => setRegister(e.target.value)}
                >
                  <option value="">All registers</option>
                  {registers.data?.items.map((r) => (
                    <option key={String(r.id)} value={String(r.id)}>
                      {String(r['name'] ?? r['register_number'] ?? 'Register')}
                    </option>
                  ))}
                </select>
              </Field>
            </>
          }
          end={
            <span className={cn(chromeText.xs, 'pb-1.5 text-ink3')}>
              {dayRangeLabel(from, today)}
            </span>
          }
        />

        {snapshots.data && snapshots.lastError && (
          <RefreshFailed
            quiet
            what="the latest till closes"
            error={snapshots.lastError}
            onRetry={snapshots.reload}
          />
        )}
        {snapshots.error && !snapshots.data ? (
          <LoadFailed
            title="Could not load till closes."
            error={snapshots.error}
            onRetry={snapshots.reload}
          />
        ) : !snapshots.data ? (
          <KpiStripSkeleton count={5} />
        ) : (
          <ReconciliationFigures
            summary={summary}
            capped={snapshots.data.capped}
            busy={snapshots.loading}
            money={money}
          />
        )}

        <ErpStack tight>
          <ErpToolbar
            label="Till close filters"
            print="params"
            sticky
            start={
              <Segments<ReconFilter>
                label="Outcome"
                value={filter}
                onChange={setFilter}
                options={snapshots.data ? outcomeOptions : FILTERS}
              />
            }
            end={
              <SearchField
                label="Search till closes"
                placeholder="Cashier, session or register"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-60 max-w-full"
                slashFocus
              />
            }
          />
          <ErpSection
            id="till-closes"
            title="Till closes"
            icon={ScaleIcon}
            count={snapshots.data ? shown.length : undefined}
            landmark
            resetKeys={[span, filter, registerId, sort, query, today]}
          >
            <DataTable
              label="Till closes"
              columns={columns}
              rows={shown}
              rowKey={keyOf}
              loading={snapshots.loading}
              failed={snapshots.error !== null}
              sort={sort || undefined}
              onSort={(next) => setSort(next ?? null)}
              activeKey={cursor.activeKey}
              onRowActivate={openClose}
              footer={
                shown.length > 1 ? (
                  <tr>
                    <th scope="row" colSpan={4} className="text-start font-medium">
                      {countOf(shown.length, 'close')}
                    </th>
                    <td className="erp-num">{money(footTotals.sales)}</td>
                    <td colSpan={2} />
                    <td className="erp-num">
                      {shown.some((row) => row.variance !== null)
                        ? money(footTotals.variance)
                        : '—'}
                    </td>
                    <td />
                  </tr>
                ) : undefined
              }
              empty={
                filtered && all.length > 0
                  ? noMatchesEmpty({
                      ...(filter !== 'all' ? { title: 'No closes with that outcome' } : {}),
                      hint: 'Try another outcome, register, or window.',
                      onClear: () => {
                        setFilter(null);
                        setRegister(null);
                        setQuery('');
                      },
                    })
                  : {
                      icon: <ScaleIcon />,
                      title: 'No till closes in this window',
                      hint: 'Each close saves a snapshot here, from Open tills or a paired terminal.',
                    }
              }
            />
          </ErpSection>
        </ErpStack>
      </ErpStack>
    </ErpPage>
  );
}
