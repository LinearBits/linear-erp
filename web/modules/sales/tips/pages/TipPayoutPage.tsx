import { useMemo, useRef } from 'react';
import { CalendarClockIcon, CoinsIcon, ReceiptIcon, UsersIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Notice, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiStrip, KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import { HEADING_CONTROL, useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed as LoadFailedPanel, NoMatches } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpSection, ErpStack, SplitView } from '@erp/components/PageKit';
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
async function loadUnpaid(signal: AbortSignal) {
  const rows: ErpRecord[] = [];
  for (let page = 1; page <= PAGES; page += 1) {
    const batch = await listEntities('TipEntry', {
      filter: { status: 'unpaid', voided: false },
      sort: '-created_at',
      page,
      size: PAGE,
      fields: TIP_FIELDS,
      signal,
    });
    rows.push(...batch.items);
    if (batch.items.length < PAGE || rows.length >= batch.total) return { rows, capped: false };
  }
  return { rows, capped: true };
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
  const [upTo, setUpTo] = useQueryParam<string>('upto', today, { pin: true });
  const [payoutOpen, setPayoutOpen] = useScreenPref<boolean>('payout:open', true);
  const formRef = useRef<HTMLDivElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const armFocus = useFocusRescue(listRef, { fallback: owedHeading });

  const unpaid = useErpResource('entity:TipEntry:tips-unpaid', loadUnpaid);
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
  const cap = formatCount(PAGE * PAGES);

  const pickEmployee = (id: string) => {
    setEmployeeId(id);
    setPayoutOpen(true);
    requestAnimationFrame(() => revealOnNarrowScreens(formRef.current));
  };
  const cursor = useListCursor(owed, (o) => o.employeeId, {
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
            title={`More than ${cap} unpaid tips`}
            description={`The figures cover the latest ${cap}. Pay some out to see the rest.`}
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
                    <PayoutForm
                      owed={owed}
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
                  count={unpaid.data ? owed.length : undefined}
                  description="Largest first. Pick a person to fill in the payout."
                  actions={
                    unpaid.data ? (
                      <span className={cn(chromeText.sm, 'erp-num font-semibold text-ink')}>
                        {money(summary.total)}
                      </span>
                    ) : undefined
                  }
                >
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
                  ) : (
                    <OwedPeopleList
                      owed={owed}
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
