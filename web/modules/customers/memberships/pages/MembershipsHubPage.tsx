import { useMemo, useRef, useState, type ReactNode } from 'react';
import {
  BadgeCheckIcon,
  CalendarClockIcon,
  HourglassIcon,
  ShieldOffIcon,
  UserPlusIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, isoDayOf, localDayStart, localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { StatTile } from '@erp/components/charts/StatParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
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

async function loadMembers(monthStart: string, today: string, signal: AbortSignal) {
  const count = (filter: Record<string, unknown>) =>
    listEntities('Member', { filter, size: 1, fields: ['id'], signal }).then((p) => p.total);
  const tiers = await listEntities('MembershipTier', {
    sort: 'name',
    size: 50,
    fields: ['id', 'name', 'discount_percent', 'points_required', 'status'],
    signal,
  });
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
      LIST_ROWS,
    ),
    active({ $lt: midnight(today) }, '-expires_at', LAPSED_ROWS),
    listEntities('Member', {
      filter: { status: 'pending' },
      sort: '-created_at',
      size: 20,
      fields: MEMBER_FIELDS,
      signal,
    }),
    count({}),
    count({ created_at: { $gte: localDayStart(monthStart) } }),
    Promise.all(STATUSES.map((status) => count({ status }))),
    Promise.all(tiers.items.map((tier) => count({ membership_tier_id: String(tier.id ?? '') }))),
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
  const data = useErpResource(`entity:Member:hub:${today}`, (signal) =>
    loadMembers(monthStart, today, signal),
  );
  const [busy, setBusy] = useState<ReadonlySet<string>>(() => new Set());
  const [keepPending, setKeepPending] = useState(false);
  const pendingBody = useRef<HTMLDivElement>(null);
  useFocusRescue(pendingBody);
  const d = data.data;
  const failed = Boolean(data.error) && !d;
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
    if (!activate) return;
    const id = String(row.id ?? '');
    if (busy.has(id)) return;
    setBusy((ids) => new Set(ids).add(id));
    try {
      await activate.run(row, {});
      setKeepPending(true);
      toast.push(activate.done, 'success');
      invalidateErpResources('entity:Member:');
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'The membership was not activated.',
        'error',
      );
    } finally {
      setBusy((ids) => {
        const next = new Set(ids);
        next.delete(id);
        return next;
      });
    }
  };

  const person = (row: ErpRecord) =>
    names.get(String(row['customer_id'] ?? '')) || String(row['name'] ?? '') || 'Member';
  const rowProps = (row: ErpRecord) => ({
    id: String(row.id ?? ''),
    name: person(row),
    number: String(row['member_number'] ?? ''),
    to: `${list}?record=${encodeURIComponent(String(row.id ?? ''))}`,
  });

  const renewStep = (row: ErpRecord) =>
    mayRenew ? { label: 'Renew', run: () => setSale(String(row.id ?? '')) } : undefined;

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
          <MoveMembersUpButton
            tiersAskPoints={d?.tiers.some((tier) => Number(tier['points_required']) > 0) ?? false}
          />
          <RefreshButton loading={data.loading} onClick={data.reload} updatedAt={data.updatedAt} />
        </>
      }
    >
      <ErpStack>
        {d && data.lastError && (
          <RefreshFailed quiet what="memberships" error={data.lastError} onRetry={data.reload} />
        )}
        {failed ? (
          <LoadFailed
            title="Could not load memberships."
            error={data.error}
            onRetry={data.reload}
          />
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

            <ErpGrid min="22rem" align="start">
              <TierBreakdown
                tiers={d?.tiers ?? NO_RECORDS}
                counts={d?.tierCounts ?? NO_COUNTS}
                total={d?.total ?? 0}
                loading={!d}
              />

              <ErpSection
                title={`Ending in the next ${HORIZON_DAYS} days`}
                count={d ? d.endingTotal + d.lateTotal : undefined}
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
                ) : (
                  <MemberList
                    label="Memberships ending soon"
                    shown={Math.min(late.length, LAPSED_ROWS) + Math.min(ending.length, LIST_ROWS)}
                    total={d.endingTotal + d.lateTotal}
                  >
                    {late.slice(0, LAPSED_ROWS).map((row) => (
                      <MemberRow
                        key={String(row.id)}
                        {...rowProps(row)}
                        meta={dated('ended', row['expires_at'], thisYear)}
                        step={renewStep(row)}
                      />
                    ))}
                    {ending.slice(0, LIST_ROWS).map((row) => (
                      <MemberRow
                        key={String(row.id)}
                        {...rowProps(row)}
                        meta={dated('ends', row['expires_at'], thisYear)}
                        step={renewStep(row)}
                      />
                    ))}
                  </MemberList>
                )}
              </ErpSection>

              {d && (d.pending.length > 0 || keepPending) && (
                <ErpSection
                  title="Waiting to start"
                  count={d.counts.pending}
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
                    ) : (
                      <MemberList
                        label="Pending members"
                        shown={Math.min(d.pending.length, LIST_ROWS)}
                        total={d.counts.pending}
                      >
                        {d.pending.slice(0, LIST_ROWS).map((row) => (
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
                                  }
                                : undefined
                            }
                          />
                        ))}
                      </MemberList>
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
