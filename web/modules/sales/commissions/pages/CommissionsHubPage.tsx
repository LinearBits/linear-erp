import { useEffect, useMemo, useRef, useState } from 'react';
import {
  CheckCircle2Icon,
  ListOrderedIcon,
  PercentIcon,
  Table2Icon,
  TrophyIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  ConfirmDialog,
  EmptyState,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isViewersRecord } from '@erp/kit/actionRules';
import { addDays, dayRangeLabel, localDayStart, localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { focusLost } from '@erp/components/focusRescue';
import { LoadFailed as LoadFailedPanel, NoMatches, SearchField } from '@erp/components/HubParts';
import {
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  focusSectionHeading,
  SplitView,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { KpiStripSkeleton, LoadFailed, SeeAll } from '@erp/components/CommerceBlocks';
import {
  LEADERBOARD_CSV_HEADER,
  leaderboard,
  leaderboardCsvRows,
  payoutTotals,
  totalPayoutDue,
} from '../lib/leaderboard';
import { approvalNotice, inEntryBatches, type EntriesResponse } from '../lib/approval';
import { CommissionKpis } from '../components/CommissionKpis';
import { CommissionSimulator } from '../components/CommissionSimulator';
import { LeaderboardTable, RANKED_LIMIT, RankedLeaderboard } from '../components/Leaderboard';
import { PayOutInspector } from '../components/PayOutInspector';
import { PayOutSheet } from '../components/PayOutSheet';
import { payableEntry, payOutOf } from '../lib/payOut';

type Span = '30' | '90' | '365';
const SPANS: readonly { value: Span; label: string }[] = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '12 months' },
];
const SPAN_VALUES = SPANS.map((s) => s.value);
const PAGE = 200;
const PAGES = 5;
type BoardView = 'ranked' | 'table';
const BOARD_VIEWS: readonly ViewToggleOption<BoardView>[] = [
  { value: 'ranked', label: 'Ranked list', icon: ListOrderedIcon },
  { value: 'table', label: 'Breakdown table', icon: Table2Icon },
];
const BOARD_MODES = BOARD_VIEWS.map((v) => v.value);
const EMPLOYEE_REF: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
];

const isPending = (row: ErpRecord) => String(row['status'] ?? '').toLowerCase() === 'pending';
const LEADERBOARD_ID = 'commission-leaderboard';
const NO_COMMISSION = 'No commission in this window';
const HOW_IT_EARNS =
  'Till sales by staff with a commission rule earn at checkout, and invoices when their rule says so.';

async function loadEntries(from: string, signal: AbortSignal) {
  const rows: ErpRecord[] = [];
  let total = 0;
  for (let page = 1; page <= PAGES; page += 1) {
    const batch = await listEntities('CommissionEntry', {
      filter: { created_at: { $gte: localDayStart(from) } },
      sort: '-created_at',
      page,
      size: PAGE,
      fields: [
        'id',
        'employee_id',
        'entry_type',
        'commission_amount',
        'commission_base',
        'status',
        'created_at',
      ],
      signal,
    });
    rows.push(...batch.items);
    total = batch.total;
    if (batch.items.length < PAGE || rows.length >= batch.total) break;
  }
  return { rows, capped: rows.length < total, total };
}

/** Everything approved and not yet paid, whenever it was earned. */
async function loadOwed(signal: AbortSignal) {
  const items: ErpRecord[] = [];
  let total = 0;
  for (let page = 1; page <= PAGES; page += 1) {
    const batch = await listEntities('CommissionEntry', {
      filter: { status: 'approved' },
      sort: '-created_at',
      page,
      size: PAGE,
      fields: ['id', 'employee_id', 'entry_type', 'commission_amount', 'status', 'payroll_item_id'],
      signal,
    });
    items.push(...batch.items);
    total = batch.total;
    if (batch.items.length < PAGE || items.length >= batch.total) break;
  }
  return { items, total };
}

/**
 * `/erp/commissions`: who earns the most commission over a window, net of
 * clawbacks and adjustments, and what is waiting for approval, approved but
 * unpaid, and paid out (linear-erp `registerCommissionsDashboard`).
 */
export default function CommissionsHubPage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [span, setSpan] = useScreenPref<Span>('window', '30', { allowed: SPAN_VALUES });
  const [confirming, setConfirming] = useState(false);
  const [approvingAll, setApprovingAll] = useState(false);
  const [boardView, setBoardView] = useViewMode<BoardView>(BOARD_MODES, 'ranked', 'leaderboard');
  const [showPayout, setShowPayout] = useScreenPref<boolean>('leaderboard:payout', true);
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');
  const today = localIsoDay();
  const from = addDays(today, -(Number(span) - 1));
  const windowLabel = dayRangeLabel(from, today);
  const entries = useErpResource(`entity:CommissionEntry:hub:${from}`, (signal) =>
    loadEntries(from, signal),
  );
  const owed = useErpResource('entity:CommissionEntry:hub-owed', loadOwed);
  const payout = useErpResource('fn:getCommissionPayout:', (signal) =>
    callErpFunction<{ readonly with_payroll?: boolean }>('getCommissionPayout', {}, signal),
  );
  const rows = useMemo(() => leaderboard(entries.data?.rows ?? []), [entries.data]);
  const totals = useMemo(() => payoutTotals(rows, entries.data?.rows ?? []), [rows, entries.data]);
  const owedEntries = useMemo(() => (owed.data?.items ?? []).filter(payableEntry), [owed.data]);
  const incomplete = Boolean(owed.data && owed.data.items.length < owed.data.total);
  const owedRows = useMemo(() => leaderboard(owedEntries), [owedEntries]);
  const owedTotal = totalPayoutDue(owedRows);
  const people = useMemo(
    () => [...rows, ...owedRows].map((row) => ({ employee_id: row.employeeId })),
    [rows, owedRows],
  );
  const names = useRefLabels(EMPLOYEE_REF, people);
  const visible = useMemo(() => {
    const query = search.trim().toLowerCase();
    const matching = status
      ? new Set(
          (entries.data?.rows ?? [])
            .filter((entry) => String(entry['status']).toLowerCase() === status)
            .map((entry) => String(entry['employee_id'])),
        )
      : null;
    return rows.filter((row) => {
      if (matching && !matching.has(row.employeeId)) return false;
      return !query || (names.get(row.employeeId) ?? row.employeeId).toLowerCase().includes(query);
    });
  }, [rows, names, entries.data, search, status]);
  const entriesPath = erpModulePath('commissions', 'entries');
  const mayEdit = can('commission_entries:edit');
  const pendingCount = totals.counts.pending;
  const canApprove = mayEdit && pendingCount > 0;
  const approved = useRef(false);
  useEffect(() => {
    if (canApprove || !approved.current) return;
    approved.current = false;
    if (focusLost()) focusSectionHeading(LEADERBOARD_ID);
  }, [canApprove]);

  const reload = () => {
    entries.reload();
    owed.reload();
    payout.reload();
  };

  const viewer = useErpViewer();
  const [payingOut, setPayingOut] = useState<string | null>(null);
  const payOut = payingOut ? payOutOf(owedEntries, payingOut) : null;
  const payoutError = payout.lastError ?? payout.error;
  const payoutReady = Boolean(payout.data && !payout.loading && !payoutError);
  // Nobody pays their own commission, and direct payout stays disabled until payout settings confirm payroll doesn't pay it.
  const mayPayOut = (employeeId: string) =>
    payoutReady &&
    payout.data?.with_payroll === false &&
    payOutOf(owedEntries, employeeId).net > 0 &&
    !isViewersRecord(
      { employee_id: employeeId },
      { ...viewer, now: new Date() },
      {
        employees: ['employee_id'],
      },
    );

  const approvePending = async () => {
    const pendingIds = (entries.data?.rows ?? []).filter(isPending).map((r) => String(r.id));
    if (pendingIds.length === 0) return setConfirming(false);
    setApprovingAll(true);
    try {
      const response = await inEntryBatches(pendingIds, (ids) =>
        callErpFunction<EntriesResponse | null>('approveCommissionEntries', { ids }),
      );
      const notice = approvalNotice(response, pendingIds.length);
      approved.current = true;
      toast.push(notice.text, notice.tone);
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not approve pending entries.',
        'error',
      );
    } finally {
      // An earlier batch may have been approved before a later one failed.
      invalidateErpResources('entity:CommissionEntry:');
      invalidateErpResources('entity:JournalEntry:');
      reload();
      setApprovingAll(false);
      setConfirming(false);
    }
  };

  return (
    <ErpPage
      size="large"
      icon={PercentIcon}
      eyebrow="Commissions"
      title="Commissions"
      description="Who earned the most, net of clawbacks, and what is waiting to be approved and paid out."
      actions={
        <RefreshButton
          loading={entries.loading || owed.loading}
          onClick={reload}
          updatedAt={[entries.updatedAt, owed.updatedAt]}
        />
      }
    >
      <ErpStack>
        {entries.error && entries.data && (
          <LoadFailed
            quiet
            what="commission entries"
            error={entries.error}
            onRetry={entries.reload}
          />
        )}
        <ErpToolbar
          label="Commission window"
          print="params"
          start={
            <>
              <Segments<Span> label="Window" value={span} onChange={setSpan} options={SPANS} />
              <span className={cn(chromeText.xs, 'text-ink3')}>{windowLabel}</span>
            </>
          }
          end={
            <>
              {can('commission_entries:create') && <CommissionSimulator money={money} />}
              {canApprove && (
                <Btn
                  size="sm"
                  variant="primary"
                  loading={approvingAll}
                  icon={<CheckCircle2Icon className="size-3.5" />}
                  onClick={() => setConfirming(true)}
                >
                  {approvingAll ? 'Approving…' : `Approve pending (${formatCount(pendingCount)})`}
                </Btn>
              )}
            </>
          }
        />
        {entries.data ? (
          <CommissionKpis
            totals={totals}
            owed={{ ...owed, data: owed.data ? { total: owedEntries.length } : undefined }}
            incomplete={incomplete}
            owedTotal={owedTotal}
            busy={entries.loading}
            money={money}
            windowLabel={windowLabel}
            entriesPath={entriesPath}
          />
        ) : (
          !entries.error && <KpiStripSkeleton count={5} />
        )}

        <SplitView
          inspectorTitle="To pay out"
          prefKey="pay-out"
          width="24rem"
          inspectorActions={<SeeAll to={`${entriesPath}?status=approved`}>Approved entries</SeeAll>}
          inspector={
            <PayOutInspector
              owed={owed}
              payoutError={payoutError}
              onRetryPayout={payout.reload}
              incomplete={incomplete}
              rows={owedRows}
              names={names}
              money={money}
              mayEdit={mayEdit}
              withPayroll={payoutReady && payout.data?.with_payroll === true}
              mayPay={mayPayOut}
              onPayOut={setPayingOut}
            />
          }
        >
          <ErpSection
            title="Leaderboard"
            icon={TrophyIcon}
            landmark
            domId={LEADERBOARD_ID}
            resetKeys={[span, boardView, showPayout, search, status]}
            count={entries.data ? visible.length : undefined}
            description={
              boardView === 'ranked' && visible.length > RANKED_LIMIT
                ? `The top ${formatCount(RANKED_LIMIT)} by net commission; the table lists everyone.`
                : undefined
            }
          >
            {entries.error && !entries.data ? (
              <LoadFailedPanel
                bare
                title="Could not load commission entries."
                error={entries.error}
                onRetry={entries.reload}
              />
            ) : (
              <ErpStack tight className="p-1.5">
                <ErpToolbar
                  label="Leaderboard view"
                  sticky={boardView === 'table'}
                  start={
                    <>
                      {rows.length > 0 && (
                        <SearchField
                          label="Find an employee"
                          value={search}
                          onChange={setSearch}
                          onClear={() => setSearch('')}
                          className="w-full sm:w-44"
                          slashFocus
                        />
                      )}
                      {rows.length > 0 && (
                        <select
                          aria-label="Employees with entries"
                          className={cn(INPUT_CLS, 'erp-select w-auto')}
                          value={status}
                          onChange={(event) => setStatus(event.target.value)}
                        >
                          <option value="">All employees</option>
                          <option value="pending">With pending entries</option>
                          <option value="approved">With approved entries</option>
                          <option value="paid">With paid entries</option>
                        </select>
                      )}
                      <ErpSwitch
                        label="Payout status"
                        checked={showPayout}
                        onChange={setShowPayout}
                      />
                    </>
                  }
                  end={
                    <>
                      <ViewToggle
                        label="Leaderboard layout"
                        options={BOARD_VIEWS}
                        value={boardView}
                        onChange={setBoardView}
                      />
                      <ReportCsvButton
                        title={`Commissions ${from} to ${today}`}
                        fileName={`commissions-${from}-to-${today}.csv`}
                        disabled={visible.length === 0}
                        header={LEADERBOARD_CSV_HEADER}
                        rows={() => leaderboardCsvRows(visible, (id) => names.get(id) ?? id)}
                      />
                    </>
                  }
                />
                {entries.loading && !entries.data ? (
                  <Skeleton className="h-40" />
                ) : rows.length === 0 && span !== '365' ? (
                  <NoMatches
                    bare
                    icon={<TrophyIcon />}
                    title={NO_COMMISSION}
                    hint={HOW_IT_EARNS}
                    clearLabel="Look back 12 months"
                    onClear={() => setSpan('365')}
                  />
                ) : rows.length === 0 ? (
                  <EmptyState
                    className="py-8"
                    icon={<TrophyIcon />}
                    title={NO_COMMISSION}
                    hint={HOW_IT_EARNS}
                    action={
                      <ButtonLink to={erpModulePath('commissions', 'rules')}>
                        Commission rules
                      </ButtonLink>
                    }
                  />
                ) : visible.length === 0 ? (
                  <NoMatches
                    bare
                    icon={<TrophyIcon />}
                    title="No matching employees"
                    hint="Try a different name or entry status."
                    clearLabel="Clear filters"
                    onClear={() => {
                      setSearch('');
                      setStatus('');
                    }}
                  />
                ) : boardView === 'table' ? (
                  <LeaderboardTable
                    rows={visible}
                    names={names}
                    money={money}
                    payout={showPayout}
                  />
                ) : (
                  <RankedLeaderboard
                    rows={visible}
                    names={names}
                    money={money}
                    payout={showPayout}
                  />
                )}
                {entries.data?.capped && (
                  <p className={cn(chromeText.xs, 'px-1.5 text-ink3')}>
                    {`From the latest ${countOf(PAGE * PAGES, 'entry', 'entries')} of ${formatCount(entries.data.total)}.`}
                  </p>
                )}
              </ErpStack>
            )}
          </ErpSection>
        </SplitView>
      </ErpStack>

      {payOut && (
        <PayOutSheet
          payOut={payOut}
          name={names.get(payOut.employeeId) ?? 'Employee'}
          money={money}
          onPaid={() => {
            invalidateErpResources('entity:CommissionEntry:');
            invalidateErpResources('entity:JournalEntry:');
            reload();
          }}
          onClose={() => setPayingOut(null)}
        />
      )}
      <ConfirmDialog
        open={confirming}
        title="Approve pending commission?"
        body={`Approves ${countOf(pendingCount, 'pending entry', 'pending entries')} from ${windowLabel}, ${money(totals.pending)} in all, and accrues them to commissions payable.`}
        confirmLabel="Approve"
        tone="primary"
        busy={approvingAll}
        onConfirm={() => void approvePending()}
        onClose={() => setConfirming(false)}
      />
    </ErpPage>
  );
}
