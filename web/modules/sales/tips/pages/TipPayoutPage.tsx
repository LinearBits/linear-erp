import { useMemo, useRef, useState } from 'react';
import { CalendarClockIcon, CoinsIcon, ReceiptIcon, UsersIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, INPUT_CLS, Notice, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, isIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpEntityField } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiStrip, KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import { HEADING_CONTROL, useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed as LoadFailedPanel, NoMatches, SearchField } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  companyDay,
  countExcludedCurrencies,
  decimalsOf,
  owedByEmployee,
  owedSummary,
} from '../lib/pool';
import { OwedPeopleList } from '../components/OwedPeopleList';
import { PayoutForm } from '../components/PayoutForm';
import { PoolCalculator, useTipPool } from '../components/PoolCalculator';

const PAGE = 200;
const PAGES = 5;
const TIP_FIELDS = ['id', 'employee_id', 'amount', 'currency', 'tip_date', 'status', 'voided'];
const EMPLOYEE_REF: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
];

type View = 'payout' | 'pool';

const VIEWS: readonly { readonly value: View; readonly label: string }[] = [
  { value: 'payout', label: 'Pay out' },
  { value: 'pool', label: 'Pool calculator' },
];
const VIEW_VALUES = VIEWS.map((v) => v.value);
const OWED_SECTION = 'who-is-owed';

/** Every unpaid tip, a page at a time (up to 1,000). */
async function loadUnpaid(signal: AbortSignal, employeeId = '', upTo = '') {
  const result = await collectPages(
    (page, size) =>
      listEntities('TipEntry', {
        filter: {
          status: 'unpaid',
          voided: false,
          ...(employeeId ? { employee_id: employeeId, tip_date: { $lte: upTo } } : {}),
        },
        sort: '-created_at',
        page,
        size,
        fields: TIP_FIELDS,
        signal,
      }),
    { size: PAGE, maxPages: PAGES, maxRequests: 25 },
  );
  return { rows: result.items, capped: result.truncated };
}

/** Below the split view's two-column width the payout form sits under the list. */
function revealOnNarrowScreens(target: HTMLElement | null) {
  if (!target || window.matchMedia('(min-width: 1024px)').matches) return;
  const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  target.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' });
}

const owedHeading = () =>
  document.getElementById(OWED_SECTION)?.querySelector<HTMLElement>(HEADING_CONTROL) ?? null;

/**
 * Tips: who is owed what, paying one person out, and a pool calculator that
 * shares a period's tips by hours, points, or equally.
 */
export default function TipPayoutPage() {
  const currency = useErpCurrency();
  const decimals = useMemo(() => decimalsOf(currency), [currency]);
  const money = (n: number) => formatMoney(n, currency);
  const zone = useErpCompany()?.timezone;
  const today = companyDay(zone);
  const [view, setView] = useQueryParam<View>('view', 'payout', { allowed: VIEW_VALUES });
  const [employeeId, setEmployeeId] = useQueryParam('employee', '');
  const [day, setUpTo] = useQueryParam<string>('upto', today, { pin: true });
  const upTo = isIsoDay(day) ? day : today;
  const [query, setQuery] = useState('');
  const [order, setOrder] = useState('amount');
  const [payoutOpen, setPayoutOpen] = useScreenPref<boolean>('payout:open', true);
  const formRef = useRef<HTMLDivElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const armFocus = useFocusRescue(listRef, { fallback: owedHeading });

  const unpaid = useReviewResource('entity:TipEntry:tips-unpaid', loadUnpaid);
  const employeeRead = useReviewResource(
    unpaid.data?.capped && view === 'payout' && employeeId
      ? `entity:TipEntry:tips-unpaid:${employeeId}:${upTo}`
      : null,
    (signal) => loadUnpaid(signal, employeeId, upTo),
  );
  const payoutRows = unpaid.data?.capped
    ? (employeeRead.data?.rows ?? [])
    : (unpaid.data?.rows ?? []);
  const payoutOwed = unpaid.data?.capped
    ? owedByEmployee(payoutRows, upTo, decimals, currency)
    : undefined;
  const owed = useMemo(
    () => owedByEmployee(unpaid.data?.rows ?? [], upTo, decimals, currency),
    [unpaid.data, upTo, decimals, currency],
  );
  const otherCurrencyTips = useMemo(
    () => countExcludedCurrencies(unpaid.data?.rows ?? [], upTo, currency),
    [unpaid.data, upTo, currency],
  );
  const summary = useMemo(() => owedSummary(owed, decimals), [owed, decimals]);
  const owedAnyDay = useMemo(
    () => owedByEmployee(unpaid.data?.rows ?? [], '', decimals, currency).length > 0,
    [unpaid.data, decimals, currency],
  );
  const dayHidesEveryone = owed.length === 0 && owedAnyDay && upTo < today;
  const pool = useTipPool(owed, summary.total, decimals);
  const people = useMemo(
    () =>
      [...owed.map((o) => o.employeeId), ...pool.roster.map((m) => m.id)].map((id) => ({
        employee_id: id,
      })),
    [owed, pool.roster],
  );
  const names = useRefLabels(EMPLOYEE_REF, people);
  const entriesPath = erpModulePath('tips', 'entries');
  const search = query.trim().toLocaleLowerCase();
  const visible = owed.filter(
    (row) => !search || names.get(row.employeeId)?.toLocaleLowerCase().includes(search),
  );
  if (order === 'oldest')
    visible.sort((a, b) => (a.oldest || '9999').localeCompare(b.oldest || '9999'));
  if (order === 'count') visible.sort((a, b) => b.count - a.count);
  if (order === 'name')
    visible.sort((a, b) =>
      (names.get(a.employeeId) ?? '').localeCompare(names.get(b.employeeId) ?? ''),
    );

  const pickEmployee = (id: string) => {
    setEmployeeId(id);
    setPayoutOpen(true);
    requestAnimationFrame(() => revealOnNarrowScreens(formRef.current));
  };
  const cursor = useListCursor(visible, (o) => o.employeeId, {
    onOpen: (o) => pickEmployee(o.employeeId),
    enabled: view === 'payout',
  });

  return (
    <ErpPage
      size="default"
      icon={CoinsIcon}
      eyebrow="Tips"
      title="Pay out tips"
      description="Tips each cashier took at checkout and is still owed. Pay a person out from a till or the bank, or work out a pool by hours or points."
      actions={
        <>
          <Segments<View>
            label="View"
            value={view}
            onChange={(v) => setView(v, { push: true })}
            options={VIEWS}
          />
          <RefreshButton
            loading={unpaid.loading}
            onClick={unpaid.reload}
            updatedAt={unpaid.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {unpaid.error && unpaid.data && (
          <LoadFailed quiet what="tips" error={unpaid.error} onRetry={unpaid.reload} />
        )}
        {unpaid.data?.capped && (
          <Notice
            badge="Partial"
            badgeTone="warning"
            title="Unpaid tips are incomplete"
            description={`The figures cover the latest ${formatCount(unpaid.data.rows.length)} tips. Pick a person to check their full balance.`}
          />
        )}
        {otherCurrencyTips > 0 && (
          <Notice
            badge="Mixed currency"
            badgeTone="warning"
            title={`${formatCount(otherCurrencyTips)} unpaid ${otherCurrencyTips === 1 ? 'tip' : 'tips'} in another currency`}
            description={`Only ${currency} tips are summed here so different currencies are not combined. Review the other entries on the tips list.`}
          />
        )}
        {unpaid.error && !unpaid.data ? (
          <LoadFailedPanel
            title="Could not load tips."
            error={unpaid.error}
            onRetry={unpaid.reload}
          />
        ) : (
          <>
            {unpaid.data ? (
              <KpiStrip label="Tip figures" busy={unpaid.loading}>
                <StatTile
                  icon={CoinsIcon}
                  label="Owed"
                  value={money(summary.total)}
                  hint={`Up to ${dayMediumLabel(upTo) || upTo}`}
                  tone={summary.total > 0 ? 'warn' : 'neutral'}
                  to={`${entriesPath}?status=unpaid`}
                />
                <StatTile
                  icon={UsersIcon}
                  label="People owed"
                  value={formatCount(summary.people)}
                />
                <StatTile
                  icon={ReceiptIcon}
                  label="Unpaid tips"
                  value={formatCount(summary.tips)}
                />
                <StatTile
                  icon={CalendarClockIcon}
                  label="Oldest unpaid"
                  value={dayMediumLabel(summary.oldest) || '—'}
                />
              </KpiStrip>
            ) : (
              <KpiStripSkeleton count={4} />
            )}

            {view === 'payout' ? (
              <SplitView
                inspectorTitle="Pay out"
                prefKey="payout:open"
                open={payoutOpen}
                onOpenChange={setPayoutOpen}
                width="24rem"
                inspectorResetKeys={[employeeId]}
                inspector={
                  <div ref={formRef} className="scroll-mt-4 p-[var(--erp-panel-pad,0.75rem)]">
                    {employeeRead.error && (
                      <LoadFailed
                        what="this employee's tips"
                        error={employeeRead.error}
                        onRetry={employeeRead.reload}
                      />
                    )}
                    <PayoutForm
                      incomplete={Boolean(
                        unpaid.error ||
                        unpaid.loading ||
                        employeeRead.error ||
                        (unpaid.data?.capped &&
                          (!employeeRead.data || employeeRead.data.capped || employeeRead.loading)),
                      )}
                      owed={payoutOwed ?? owed}
                      employeeId={employeeId}
                      upTo={upTo}
                      names={names}
                      money={money}
                      onEmployee={setEmployeeId}
                      onUpTo={setUpTo}
                      onPaid={() => armFocus(() => listRef.current?.querySelector('button'))}
                    />
                  </div>
                }
              >
                <ErpSection
                  id="who-is-owed"
                  domId={OWED_SECTION}
                  title="Who is owed"
                  icon={UsersIcon}
                  landmark
                  resetKeys={[upTo]}
                  count={unpaid.data ? visible.length : undefined}
                  description="Pick a person to fill in the payout."
                  actions={
                    unpaid.data ? (
                      <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                        {money(summary.total)}
                      </span>
                    ) : undefined
                  }
                >
                  {owed.length > 0 && (
                    <ErpToolbar
                      label="Find a person"
                      start={
                        <>
                          <SearchField
                            label="Search employees"
                            value={query}
                            onChange={setQuery}
                            onClear={() => setQuery('')}
                            slashFocus
                            className="w-52 max-w-full"
                          />
                          <select
                            aria-label="Order employees"
                            value={order}
                            onChange={(event) => setOrder(event.target.value)}
                            className={cn(INPUT_CLS, 'w-auto max-w-full')}
                          >
                            <option value="amount">Largest payout</option>
                            <option value="oldest">Oldest tip</option>
                            <option value="count">Most tips</option>
                            <option value="name">Employee name</option>
                          </select>
                        </>
                      }
                    />
                  )}
                  {!unpaid.data ? (
                    <Skeleton className="m-3 h-24" />
                  ) : dayHidesEveryone ? (
                    <NoMatches
                      bare
                      hint={`Every unpaid tip is dated after ${dayMediumLabel(upTo) || upTo}.`}
                      clearLabel="Show tips up to today"
                      onClear={() => setUpTo(null)}
                      focusAfterClear={() => listRef.current?.querySelector<HTMLElement>('button')}
                    />
                  ) : owed.length === 0 ? (
                    <EmptyState
                      className="py-8"
                      icon={<CoinsIcon />}
                      title="Nobody is owed tips"
                      hint="Tips appear here when a sale takes one at checkout."
                      action={<ButtonLink to={entriesPath}>Tip entries</ButtonLink>}
                    />
                  ) : visible.length === 0 ? (
                    <NoMatches bare title="No matching employees" onClear={() => setQuery('')} />
                  ) : (
                    <OwedPeopleList
                      owed={visible}
                      selectedId={employeeId}
                      rowProps={cursor.rowProps}
                      listRef={listRef}
                      names={names}
                      money={money}
                      onSelect={pickEmployee}
                    />
                  )}
                </ErpSection>
              </SplitView>
            ) : (
              <PoolCalculator
                pool={pool}
                names={names}
                money={money}
                totalOwed={summary.total}
                upTo={upTo}
                onUpTo={setUpTo}
              />
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
