import { useMemo, useRef, useState, type ReactNode } from 'react';
import {
  BadgeCheckIcon,
  CalendarClockIcon,
  HourglassIcon,
  ShieldOffIcon,
  UserPlusIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, EmptyState, Skeleton, useToast, INPUT_CLS, cn, chromeText } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, isoDayOf, localDayStart, localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { StatTile } from '@erp/components/charts/StatParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import {
  KpiStrip,
  KpiStripSkeleton,
  LoadFailed as RefreshFailed,
  SeeAll,
} from '@erp/components/CommerceBlocks';
import { MEMBER_ACTIONS } from '../lib/actions';
import { MemberList, MemberRow } from '../components/MemberRow';
import { MembershipSaleSheet } from '../components/MembershipSaleSheet';
import { MoveMembersUpButton } from '../components/MoveMembersUpButton';
import { TierBreakdown } from '../components/TierBreakdown';
import { expiringSoon, lapsed } from '../lib/membershipsHub';

const STATUSES = ['active', 'pending', 'suspended', 'inactive'] as const;
type MemberStatus = (typeof STATUSES)[number];
const NO_RECORDS: readonly ErpRecord[] = [];
const NO_COUNTS: readonly number[] = [];
const HORIZON_DAYS = 30;
const LAPSED_ROWS = 4;
const LIST_ROWS = 8;
const QUEUE_SAMPLE = 20;
const CUSTOMER_REF: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
];
const MEMBER_FIELDS = [
  'id',
  'member_number',
  'customer_id',
  'name',
  'membership_tier_id',
  'status',
  'joined_at',
  'expires_at',
];

/**
 * "ends Dec 4": a member date by its calendar day, naming the year only outside
 * `thisYear` ("ended Nov 30, 2025"; the tooltip always has it); nothing without one.
 */
function dated(label: string, value: unknown, thisYear: string): ReactNode {
  const day = isoDayOf(value);
  return day ? (
    <>
      {label} <Timestamp value={day} show={day.startsWith(thisYear) ? 'short' : 'date'} />
    </>
  ) : null;
}

async function loadMembers(
  monthStart: string,
  today: string,
  canViewTiers: boolean,
  signal: AbortSignal,
) {
  const count = (filter: Record<string, unknown>) =>
    listEntities('Member', { filter, size: 1, fields: ['id'], signal }).then((p) => p.total);
  let moreTiers = false;
  const tiers = canViewTiers
    ? await collectPages(
        async (page, size) => {
          const result = await listEntities('MembershipTier', {
            sort: 'id',
            page,
            size,
            fields: ['id', 'name', 'discount_percent', 'points_required', 'status'],
            signal,
          });
          moreTiers = result.hasMore;
          return result;
        },
        { maxPages: Infinity },
      )
    : { items: [], truncated: false };
  const tierIds = new Set(tiers.items.map((tier) => tier.id));
  if (tiers.truncated || moreTiers || tierIds.size !== tiers.items.length)
    throw new Error('The tier list changed while it was being read. Refresh memberships.');
  const countTiers = async () => {
    if (!tiers.items.length) return [];
    const grouped = await listEntities('Member', {
      groupBy: 'membership_tier_id',
      size: 200,
      signal,
    });
    if (grouped.groupCounts)
      return tiers.items.map((tier) => grouped.groupCounts?.[String(tier.id)] ?? 0);
    const counts: number[] = [];
    for (let start = 0; start < tiers.items.length; start += 8) {
      counts.push(
        ...(await Promise.all(
          tiers.items
            .slice(start, start + 8)
            .map((tier) => count({ membership_tier_id: String(tier.id) })),
        )),
      );
    }
    return counts;
  };
  // An end date is stored as its day at midnight UTC.
  const midnight = (day: string) => `${day}T00:00:00Z`;
  const active = (expires_at: Record<string, string>, sort: string, size: number) =>
    listEntities('Member', {
      filter: { status: 'active', expires_at },
      sort,
      size,
      fields: MEMBER_FIELDS,
      signal,
    });
  const [ending, late, pending, all, fresh, statusCounts, tierCounts] = await Promise.all([
    active(
      { $gte: midnight(today), $lt: midnight(addDays(today, HORIZON_DAYS + 1)) },
      'expires_at',
      QUEUE_SAMPLE,
    ),
    active({ $lt: midnight(today) }, '-expires_at', QUEUE_SAMPLE),
    listEntities('Member', {
      filter: { status: 'pending' },
      sort: '-created_at',
      size: QUEUE_SAMPLE,
      fields: MEMBER_FIELDS,
      signal,
    }),
    count({}),
    count({ created_at: { $gte: localDayStart(monthStart) } }),
    Promise.all(STATUSES.map((status) => count({ status }))),
    countTiers(),
  ]);
  return {
    tiers: tiers.items,
    tierCounts,
    active: [...ending.items, ...late.items],
    endingTotal: ending.total,
    lateTotal: late.total,
    pending: pending.items,
    total: all,
    fresh,
    counts: Object.fromEntries(STATUSES.map((s, i) => [s, statusCounts[i] ?? 0])) as Record<
      MemberStatus,
      number
    >,
  };
}

/**
 * `/erp/memberships`: members by tier, who joined this month, memberships
 * ending in the next 30 days or already past their date, and pending
 * members to activate (linear-erp `Members` / `MembershipTiers` overview).
 */
export default function MembershipsHubPage() {
  const can = useErpCan();
  const toast = useToast();
  const today = localIsoDay();
  const thisYear = today.slice(0, 4);
  const monthStart = `${today.slice(0, 7)}-01`;
  const horizon = addDays(today, HORIZON_DAYS);
  const canViewTiers = can('membership_tiers:view');
  const data = useErpResource(`entity:Member:hub:${today}:${canViewTiers}`, (signal) =>
    loadMembers(monthStart, today, canViewTiers, signal),
  );
  const [busy, setBusy] = useState<ReadonlySet<string>>(() => new Set());
  const activating = useRef(new Set<string>());
  const [activated, setActivated] = useState<ReadonlySet<ErpRecord>>(() => new Set());
  const [query, setQuery] = useState('');
  const [expiry, setExpiry] = useState('');
  const [moreEnding, setMoreEnding] = useState(false);
  const [morePending, setMorePending] = useState(false);
  const [keepPending, setKeepPending] = useState(false);
  const pendingBody = useRef<HTMLDivElement>(null);
  useFocusRescue(pendingBody);
  const d = data.data;
  const readError = data.error ?? data.lastError ?? null;
  const failed = Boolean(readError) && !d;
  const current = Boolean(d && !data.loading && !readError);
  const ending = useMemo(
    () => (d ? expiringSoon(d.active, today, horizon) : []),
    [d, today, horizon],
  );
  const late = useMemo(() => (d ? lapsed(d.active, today) : []), [d, today]);
  const people = useMemo(() => [...ending, ...late, ...(d?.pending ?? [])], [ending, late, d]);
  const names = useRefLabels(CUSTOMER_REF, people);
  const activate = MEMBER_ACTIONS.find((a) => a.id === 'activate');
  const mayActivate = activate !== undefined && can(activate.permission ?? 'members:edit');
  const list = erpModulePath('memberships', 'members');
  // `null` closed, '' sells a new membership, an id renews that one.
  const [sale, setSale] = useState<string | null>(null);
  const mayRenew = can('members:edit');

  const runActivate = async (row: ErpRecord) => {
    if (!activate || !current || !mayActivate) return;
    const id = String(row.id ?? '');
    if (!id || activating.current.has(id) || busy.has(id) || activated.has(row)) return;
    activating.current.add(id);
    setBusy((ids) => new Set(ids).add(id));
    try {
      await activate.run(row, {});
      setActivated((rows) => new Set(rows).add(row));
      setKeepPending(true);
      toast.push(activate.done, 'success');
      invalidateErpResources('entity:Member:');
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'The membership was not activated.',
        'error',
      );
    } finally {
      activating.current.delete(id);
      setBusy((ids) => {
        const next = new Set(ids);
        next.delete(id);
        return next;
      });
    }
  };

  const person = (row: ErpRecord) =>
    names.get(String(row['customer_id'] ?? '')) || String(row['name'] ?? '') || 'Member';
  const term = query.trim().toLowerCase();
  const matches = (row: ErpRecord) =>
    !term ||
    [person(row), String(row['member_number'] ?? '')].some((value) =>
      value.toLowerCase().includes(term),
    );
  const pending = (d?.pending ?? []).filter(matches);
  const expired = expiry === 'ending' ? [] : late.filter(matches);
  const upcoming = expiry === 'expired' ? [] : ending.filter(matches);
  const expiryCount =
    (expiry === 'ending' ? 0 : (d?.lateTotal ?? 0)) +
    (expiry === 'expired' ? 0 : (d?.endingTotal ?? 0));
  const shownLate = moreEnding || term ? expired : expired.slice(0, LAPSED_ROWS);
  const shownUpcoming = moreEnding || term ? upcoming : upcoming.slice(0, LIST_ROWS);
  const shownPending = morePending || term ? pending : pending.slice(0, LIST_ROWS);
  const rowProps = (row: ErpRecord) => ({
    id: String(row.id ?? ''),
    name: person(row),
    number: String(row['member_number'] ?? ''),
    to: `${list}?record=${encodeURIComponent(String(row.id ?? ''))}`,
  });

  const renewStep = (row: ErpRecord) =>
    mayRenew && row.id
      ? {
          label: 'Renew',
          disabled: !current,
          run: () => setSale(String(row.id)),
        }
      : undefined;

  return (
    <ErpPage
      size="default"
      icon={BadgeCheckIcon}
      eyebrow="Memberships"
      title="Memberships"
      description="Members by tier, who joined lately, and memberships about to end."
      actions={
        <>
          {can('members:create') && (
            <Btn
              variant="primary"
              icon={<BadgeCheckIcon aria-hidden="true" className="size-3.5" />}
              onClick={() => setSale('')}
            >
              Sell a membership
            </Btn>
          )}
          {can('members:create') && <NewButton noun="member" to={`${list}?new=1`} />}
          {current && (
            <MoveMembersUpButton
              tiersAskPoints={d?.tiers.some((tier) => Number(tier['points_required']) > 0) ?? false}
            />
          )}
          <RefreshButton loading={data.loading} onClick={data.reload} updatedAt={data.updatedAt} />
        </>
      }
    >
      <ErpStack>
        {d && readError && (
          <RefreshFailed quiet what="memberships" error={readError} onRetry={data.reload} />
        )}
        {failed ? (
          <LoadFailed title="Could not load memberships." error={readError} onRetry={data.reload} />
        ) : (
          <>
            {!d ? (
              <KpiStripSkeleton count={5} />
            ) : (
              <KpiStrip label="Membership figures" busy={data.loading}>
                <StatTile
                  label="Active members"
                  value={formatCount(d.counts.active)}
                  hint={`${formatCount(d.total)} in all`}
                  icon={UsersIcon}
                  tone="good"
                  to={`${list}?status=active`}
                />
                <StatTile
                  label="Joined this month"
                  value={formatCount(d.fresh)}
                  icon={UserPlusIcon}
                />
                <StatTile
                  label="Waiting to start"
                  value={formatCount(d.counts.pending)}
                  icon={HourglassIcon}
                  tone={d.counts.pending > 0 ? 'warn' : 'neutral'}
                  to={`${list}?status=pending`}
                />
                <StatTile
                  label={`Ending in ${HORIZON_DAYS} days`}
                  value={formatCount(d.endingTotal)}
                  hint={
                    d.lateTotal ? `${formatCount(d.lateTotal)} already past their date` : undefined
                  }
                  icon={CalendarClockIcon}
                  tone={d.lateTotal > 0 ? 'bad' : d.endingTotal > 0 ? 'warn' : 'neutral'}
                />
                <StatTile
                  label="Suspended"
                  value={formatCount(d.counts.suspended)}
                  icon={ShieldOffIcon}
                  to={`${list}?status=suspended`}
                />
              </KpiStrip>
            )}

            {d && people.length > 0 && (
              <div className="flex flex-wrap items-center gap-2">
                <SearchField
                  label="Find a member in the queues"
                  placeholder="Name or member number"
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  className="w-64 max-w-full"
                />
                {d.endingTotal + d.lateTotal + d.counts.pending > people.length && (
                  <span className={cn(chromeText.xs, 'text-ink3')}>
                    Search covers the {countOf(people.length, 'loaded member')}.
                  </span>
                )}
              </div>
            )}
            <ErpGrid min="22rem" align="start">
              {canViewTiers && (
                <TierBreakdown
                  tiers={d?.tiers ?? NO_RECORDS}
                  counts={d?.tierCounts ?? NO_COUNTS}
                  total={d?.total ?? 0}
                  loading={!d}
                />
              )}

              <ErpSection
                title={`Ending in the next ${HORIZON_DAYS} days`}
                count={d ? (term ? expired.length + upcoming.length : expiryCount) : undefined}
                actions={
                  d && (ending.length > 0 || late.length > 0) ? (
                    <select
                      aria-label="Renewal window"
                      className={cn(INPUT_CLS, 'w-auto max-w-full')}
                      value={expiry}
                      onChange={(event) => setExpiry(event.target.value)}
                    >
                      <option value="">All renewals</option>
                      <option value="expired">Already expired</option>
                      <option value="ending">Ending soon</option>
                    </select>
                  ) : undefined
                }
                description="Active memberships near their end date, and ones already past it."
                landmark
                bodyClassName="p-1.5"
              >
                {!d ? (
                  <Skeleton className="h-24 w-full" ariaLabel="Loading memberships ending soon" />
                ) : ending.length === 0 && late.length === 0 ? (
                  <EmptyState
                    className="py-5"
                    icon={<CalendarClockIcon />}
                    title="No memberships end soon"
                    action={
                      <ButtonLink to={`${list}?status=active`} variant="ghost">
                        Active members
                      </ButtonLink>
                    }
                  />
                ) : expired.length + upcoming.length === 0 ? (
                  <EmptyState
                    title="No matching renewals"
                    action={
                      <Btn
                        variant="quiet"
                        onClick={() => {
                          setExpiry('');
                          setQuery('');
                        }}
                      >
                        Clear filters
                      </Btn>
                    }
                  />
                ) : (
                  <>
                    <MemberList
                      label="Memberships ending soon"
                      shown={shownLate.length + shownUpcoming.length}
                      total={term ? expired.length + upcoming.length : expiryCount}
                    >
                      {shownLate.map((row) => (
                        <MemberRow
                          key={String(row.id)}
                          {...rowProps(row)}
                          meta={dated('ended', row['expires_at'], thisYear)}
                          step={renewStep(row)}
                        />
                      ))}
                      {shownUpcoming.map((row) => (
                        <MemberRow
                          key={String(row.id)}
                          {...rowProps(row)}
                          meta={dated('ends', row['expires_at'], thisYear)}
                          step={renewStep(row)}
                        />
                      ))}
                    </MemberList>
                    {!term && (expired.length > LAPSED_ROWS || upcoming.length > LIST_ROWS) && (
                      <Btn
                        variant="quiet"
                        aria-expanded={moreEnding}
                        onClick={() => setMoreEnding(!moreEnding)}
                      >
                        {moreEnding
                          ? 'Show fewer renewals'
                          : `Show all ${countOf(expired.length + upcoming.length, 'loaded renewal')}`}
                      </Btn>
                    )}
                  </>
                )}
              </ErpSection>

              {d && (d.pending.length > 0 || keepPending) && (
                <ErpSection
                  title="Waiting to start"
                  count={term ? pending.length : d.counts.pending}
                  description="Pending memberships, newest first. Activate one to start its benefits."
                  landmark
                  actions={<SeeAll to={`${list}?status=pending`}>All pending</SeeAll>}
                  bodyClassName="p-1.5"
                >
                  <div
                    ref={pendingBody}
                    tabIndex={d.pending.length === 0 ? -1 : undefined}
                    className="rounded outline-none"
                  >
                    {d.pending.length === 0 ? (
                      <EmptyState
                        className="py-5"
                        icon={<HourglassIcon />}
                        title="Nobody is waiting to start."
                      />
                    ) : pending.length === 0 ? (
                      <EmptyState
                        title="No matching pending members"
                        action={
                          <Btn variant="quiet" onClick={() => setQuery('')}>
                            Clear search
                          </Btn>
                        }
                      />
                    ) : (
                      <>
                        <MemberList
                          label="Pending members"
                          shown={shownPending.length}
                          total={term ? pending.length : d.counts.pending}
                        >
                          {shownPending.map((row) => (
                            <MemberRow
                              key={String(row.id)}
                              {...rowProps(row)}
                              meta={dated('joined', row['joined_at'], thisYear)}
                              step={
                                mayActivate
                                  ? {
                                      label: 'Activate',
                                      run: () => void runActivate(row),
                                      busy: busy.has(String(row.id)),
                                      disabled: !current || !row.id || activated.has(row),
                                    }
                                  : undefined
                              }
                            />
                          ))}
                        </MemberList>
                        {!term && pending.length > LIST_ROWS && (
                          <Btn
                            variant="quiet"
                            aria-expanded={morePending}
                            onClick={() => setMorePending(!morePending)}
                          >
                            {morePending
                              ? 'Show fewer pending members'
                              : `Show all ${countOf(pending.length, 'loaded pending member')}`}
                          </Btn>
                        )}
                      </>
                    )}
                  </div>
                </ErpSection>
              )}
            </ErpGrid>
          </>
        )}
      </ErpStack>
      {sale !== null && <MembershipSaleSheet memberId={sale} onClose={() => setSale(null)} />}
    </ErpPage>
  );
}
