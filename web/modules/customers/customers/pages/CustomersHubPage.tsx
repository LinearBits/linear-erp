import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  CalendarClockIcon,
  GlobeIcon,
  MergeIcon,
  MessageCircleQuestionIcon,
  PieChartIcon,
  SparklesIcon,
  TagsIcon,
  UserPlusIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayMediumLabel, localDayStart, localIsoDay } from '@erp/kit/days';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { formatCount, formatDecimal, formatMoney, formatPercent } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import {
  ErpColumns,
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { LoadFailed as SectionLoadFailed, SearchField } from '@erp/components/HubParts';
import {
  StudioQuickActions,
  StudioStatBar,
  type StudioQuickAction,
} from '@erp/components/StudioStatBar';
import { KpiStripSkeleton, LoadFailed, Monogram, SeeAll } from '@erp/components/CommerceBlocks';
import {
  CappedNote,
  DateText,
  FindCustomer,
  ROW_LINK,
  RowsSkeleton,
} from '../components/ListParts';
import { DoublesSheet } from '../components/DoublesSheet';
import { TopCustomers } from '../components/TopCustomers';
import { countRecords } from '../lib/customerApi';
import { monthStart, num, text } from '../lib/customer360';
import { profilePath } from '../lib/format';

/**
 * `/erp/customers`: the customer hub (linear-erp `CustomerManagementHub`):
 * how many customers there are and who joined this month, who buys the most,
 * and the segments and groups they fall into. Every name opens the profile.
 */
export default function CustomersHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const today = localIsoDay();
  const since = monthStart(today);
  const thisMonth = {
    created_at: { $gte: localDayStart(since), $lt: localDayStart(addDays(today, 1)) },
  };
  const [query, setQuery] = useState('');
  const [page, setPage] = useState(1);
  const [missingOnly, setMissingOnly] = useState(false);

  const [topReadAt, setTopReadAt] = useState<number | null>(null);
  const [doubles, setDoubles] = useState(false);
  const counts = useReviewResource(`entity:Customer:hub-counts:${today}`, async (signal) => {
    const [all, fresh, vip, blocked] = await Promise.all([
      countRecords('Customer', {}, signal),
      countRecords('Customer', thisMonth, signal),
      countRecords('Customer', { status: 'vip' }, signal),
      countRecords('Customer', { status: 'blocked' }, signal),
    ]);
    return { all, fresh, vip, blocked };
  });
  const newest = useReviewResource(
    `entity:Customer:hub-new:${today}:${page}:${query.trim()}`,
    (signal) =>
      listEntities('Customer', {
        filter: thisMonth,
        page,
        ...(query.trim() ? { q: query.trim(), searchFields: ['full_name', 'email', 'phone'] } : {}),
        sort: '-created_at',
        size: 8,
        fields: ['id', 'full_name', 'email', 'phone', 'created_at', 'customer_type'],
        signal,
      }),
  );
  const segmentsOn = can('customer_segments:view');
  const segments = useReviewResource(segmentsOn ? 'entity:CustomerSegment:hub' : null, (signal) =>
    listEntities('CustomerSegment', {
      filter: { status: 'active' },
      sort: '-customer_count',
      size: 8,
      fields: ['id', 'name', 'customer_count', 'avg_ltv', 'avg_order_frequency'],
      signal,
    }),
  );
  const groupsOn = can('customer_groups:view');
  const groups = useReviewResource(groupsOn ? 'entity:CustomerGroup:hub' : null, (signal) =>
    listEntities('CustomerGroup', {
      filter: { is_active: true },
      sort: 'name',
      size: 12,
      fields: ['id', 'name', 'discount_percentage', 'description'],
      signal,
    }),
  );

  const c = counts.data;
  const segmentRows = segments.data?.items ?? [];
  const segmentTotal = segmentRows.reduce((sum, s) => sum + num(s['customer_count']), 0);
  const newRows = newest.data?.items ?? [];
  const visibleNew = missingOnly
    ? newRows.filter((row) => !text(row['email']).trim() && !text(row['phone']).trim())
    : newRows;
  const newPages = Math.ceil((newest.data?.total ?? 0) / 8);
  const clearNew = () => {
    setPage(1);
    setQuery('');
    setMissingOnly(false);
  };
  const groupRows = groups.data?.items ?? [];
  const directory = erpModulePath('customers', 'directory');
  const segmentsPath = erpModulePath('sales', 'customer-segments');
  const groupsPath = erpModulePath('sales', 'customer-groups');
  const mayCreate = can('customers:create');
  const createPath = `${directory}?new=1`;

  return (
    <ErpPage
      size="default"
      icon={UsersIcon}
      eyebrow="Customers"
      title="Customers"
      description="Who your customers are, who joined this month, and who buys the most. Open anyone for their full profile."
      actions={
        <RefreshButton
          loading={counts.loading || newest.loading || segments.loading || groups.loading}
          updatedAt={[
            counts.updatedAt,
            newest.updatedAt,
            topReadAt,
            ...(segmentsOn ? [segments.updatedAt] : []),
            ...(groupsOn ? [groups.updatedAt] : []),
          ]}
          onClick={() => {
            counts.reload();
            newest.reload();
            segments.reload();
            groups.reload();
            invalidateErpResources('customers:hub:top:');
          }}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Customer tools"
          align="end"
          data-print="hide"
          start={
            <div className="w-full max-w-md">
              <FindCustomer
                label="Find a customer"
                name="find-customer"
                placeholder="Name, email, or phone"
                slashFocus
              />
            </div>
          }
          end={mayCreate ? <NewButton noun="customer" to={createPath} /> : undefined}
        />

        <StudioQuickActions
          label="Customer shortcuts"
          actions={
            [
              { id: 'dir', label: 'Directory', icon: UsersIcon, to: directory },
              {
                id: 'insights',
                label: 'Insights',
                icon: PieChartIcon,
                to: erpModulePath('customers', 'insights'),
              },
              ...(can('customerenquiry:view')
                ? [
                    {
                      id: 'enquiries',
                      label: 'Enquiries',
                      icon: MessageCircleQuestionIcon,
                      to: erpModulePath('customers', 'enquiries'),
                    },
                    {
                      id: 'follow-ups',
                      label: 'Follow-ups',
                      icon: CalendarClockIcon,
                      to: erpModulePath('customers', 'follow-ups'),
                    },
                  ]
                : []),
              ...(segmentsOn
                ? [{ id: 'segments', label: 'Segments', icon: SparklesIcon, to: segmentsPath }]
                : []),
              ...(groupsOn
                ? [{ id: 'groups', label: 'Groups', icon: TagsIcon, to: groupsPath }]
                : []),
              ...(can('customers:edit')
                ? [
                    {
                      id: 'portal',
                      label: 'Customer page',
                      icon: GlobeIcon,
                      to: erpModulePath('customers', 'portal'),
                    },
                  ]
                : []),
              ...(can('customers:archive')
                ? [
                    {
                      id: 'doubles',
                      label: 'Find duplicates',
                      icon: MergeIcon,
                      onClick: () => setDoubles(true),
                    },
                  ]
                : []),
            ] satisfies StudioQuickAction[]
          }
        />
        {counts.error && !c && (
          <SectionLoadFailed
            title="Could not load customer counts."
            error={counts.error}
            onRetry={counts.reload}
          />
        )}
        {counts.error && c && (
          <LoadFailed quiet what="customer counts" error={counts.error} onRetry={counts.reload} />
        )}
        {!c ? (
          !counts.error && <KpiStripSkeleton />
        ) : (
          <StudioStatBar
            label="Customer figures"
            items={[
              {
                id: 'all',
                label: 'Customers',
                value: formatCount(c.all),
                icon: UsersIcon,
                to: directory,
              },
              {
                id: 'new',
                label: 'New this month',
                value: formatCount(c.fresh),
                hint: dayMediumLabel(since),
                icon: UserPlusIcon,
                tone: c.fresh > 0 ? 'good' : 'neutral',
              },
              {
                id: 'vip',
                label: 'VIP',
                value: formatCount(c.vip),
                icon: SparklesIcon,
                tone: c.vip > 0 ? 'accent' : 'neutral',
                to: `${directory}?status=vip`,
              },
              {
                id: 'blocked',
                label: 'Blocked',
                value: formatCount(c.blocked),
                icon: UsersIcon,
                tone: c.blocked > 0 ? 'bad' : 'neutral',
                to: `${directory}?status=blocked`,
              },
            ]}
          />
        )}

        <ErpColumns>
          <TopCustomers today={today} onReadAt={setTopReadAt} />

          <ErpSection
            id="new-this-month"
            title="New this month"
            icon={UserPlusIcon}
            count={c?.fresh}
            description="Newest first. Open anyone for their full profile."
            actions={<SeeAll to={directory}>All customers</SeeAll>}
            bodyClassName="p-1.5"
            landmark
          >
            <ErpToolbar
              label="New customer filters"
              start={
                <>
                  <SearchField
                    label="Search new customers"
                    placeholder="Name, email or phone"
                    value={query}
                    onChange={(value) => {
                      setQuery(value);
                      setPage(1);
                    }}
                  />
                  <ErpSwitch
                    label="Missing contact details on this page"
                    checked={missingOnly}
                    onChange={setMissingOnly}
                  />
                </>
              }
            />
            {newest.error ? (
              <SectionLoadFailed
                bare
                title="Could not load new customers."
                error={newest.error}
                onRetry={newest.reload}
              />
            ) : newest.loading && !newest.data ? (
              <RowsSkeleton className="p-1.5" label="Loading new customers" />
            ) : visibleNew.length === 0 && (query.trim() || missingOnly || page > 1) ? (
              <EmptyState
                title={
                  missingOnly ? 'No missing contacts on this page' : 'No matching new customers'
                }
                action={
                  <Btn variant="quiet" onClick={clearNew}>
                    Clear new customer filters
                  </Btn>
                }
              />
            ) : visibleNew.length === 0 ? (
              <EmptyState
                className="py-6"
                icon={<UserPlusIcon />}
                title="Nobody new yet this month"
                hint="Customers added at the till or in the directory appear here."
                action={
                  mayCreate ? (
                    <NewButton noun="customer" to={createPath} shortcut={false} />
                  ) : undefined
                }
              />
            ) : (
              <>
                <ul className="flex flex-col" aria-label="New customers this month">
                  {visibleNew.map((row: ErpRecord) => {
                    const name = pickRecordLabel(row);
                    return (
                      <li key={String(row.id)}>
                        <Link to={profilePath(String(row.id ?? ''))} className={ROW_LINK}>
                          <Monogram name={name} size="sm" />
                          <span className="min-w-0 flex-1">
                            <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                              {name}
                            </span>
                            <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                              {text(row['email']) || text(row['phone']) || 'No contact details'}
                            </span>
                          </span>
                          <span className={cn(chromeText.xs, 'erp-num shrink-0 text-ink3')}>
                            <DateText value={row['created_at']} empty="" />
                          </span>
                        </Link>
                      </li>
                    );
                  })}
                </ul>
                <CappedNote
                  shown={visibleNew.length}
                  total={missingOnly ? newRows.length : newest.data?.total}
                  one="new customer"
                  className="px-1.5 pt-1"
                />
              </>
            )}
            {(page > 1 || newPages > 1) && (
              <div className="flex items-center justify-end gap-2 p-2">
                <Btn
                  variant="quiet"
                  size="sm"
                  disabled={page <= 1 || newest.loading}
                  onClick={() => setPage(page - 1)}
                >
                  Newer customers
                </Btn>
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  Page {page} of {Math.max(newPages, page)}
                </span>
                <Btn
                  variant="quiet"
                  size="sm"
                  disabled={page >= newPages || newest.loading}
                  onClick={() => setPage(page + 1)}
                >
                  Older customers
                </Btn>
              </div>
            )}
          </ErpSection>

          {segmentsOn && (
            <ErpSection
              id="segments"
              title="Segments"
              icon={PieChartIcon}
              count={segments.data?.total}
              description="Active segments, largest first."
              actions={<SeeAll to={segmentsPath}>Manage</SeeAll>}
              padded
            >
              {segments.error ? (
                <SectionLoadFailed
                  bare
                  title="Could not load segments."
                  error={segments.error}
                  onRetry={segments.reload}
                />
              ) : segments.loading && !segments.data ? (
                <Skeleton className="h-24 w-full" />
              ) : segmentRows.length === 0 ? (
                <EmptyState
                  className="py-4"
                  icon={<PieChartIcon />}
                  title="No active segments"
                  hint="Segments group customers by behavior, such as high value or lapsed."
                  action={
                    can('customer_segments:create') ? (
                      <ButtonLink to={`${segmentsPath}?new=1`}>New segment</ButtonLink>
                    ) : undefined
                  }
                />
              ) : (
                <>
                  <BreakdownList
                    label="Customers per segment"
                    rows={segmentRows.map((s) => {
                      const denom = c?.all && c.all > 0 ? c.all : segmentTotal;
                      return {
                        key: String(s.id),
                        name: text(s['name']) || 'Segment',
                        value: formatCount(num(s['customer_count'])),
                        detail: `Avg. lifetime value ${s['avg_ltv'] == null ? '—' : formatMoney(num(s['avg_ltv']), currency)} · ${s['avg_order_frequency'] == null ? '—' : formatDecimal(num(s['avg_order_frequency']), 1)} orders`,
                        share: denom > 0 ? Math.min(1, num(s['customer_count']) / denom) : 0,
                      };
                    })}
                  />
                  <CappedNote
                    shown={segmentRows.length}
                    total={segments.data?.total}
                    one="segment"
                    className="pt-2"
                  />
                </>
              )}
            </ErpSection>
          )}

          {groupsOn && (
            <ErpSection
              id="groups"
              title="Groups"
              icon={TagsIcon}
              count={groups.data?.total}
              description="Standing discounts for wholesale, staff, and other groups."
              actions={<SeeAll to={groupsPath}>Manage</SeeAll>}
              bodyClassName="p-1.5"
            >
              {groups.error ? (
                <SectionLoadFailed
                  bare
                  title="Could not load groups."
                  error={groups.error}
                  onRetry={groups.reload}
                />
              ) : groups.loading && !groups.data ? (
                <Skeleton className="m-1.5 h-24" />
              ) : groupRows.length === 0 ? (
                <EmptyState
                  className="py-4"
                  icon={<TagsIcon />}
                  title="No customer groups"
                  hint="A group gives its customers a standing discount, such as wholesale."
                  action={
                    can('customer_groups:create') ? (
                      <ButtonLink to={`${groupsPath}?new=1`}>New group</ButtonLink>
                    ) : undefined
                  }
                />
              ) : (
                <>
                  <ErpGrid as="ul" min="13rem" label="Customer groups">
                    {groupRows.map((g) => {
                      const discount = num(g['discount_percentage']);
                      return (
                        <li
                          key={String(g.id)}
                          className="flex items-center gap-2 rounded-[calc(var(--radius)-2px)] border border-edge px-2.5 py-2"
                        >
                          <span className="min-w-0 flex-1">
                            <Link
                              to={`${groupsPath}?record=${encodeURIComponent(String(g.id))}`}
                              className={cn(
                                chromeText.sm,
                                'block truncate text-ink hover:underline',
                              )}
                            >
                              {text(g['name']) || 'Group'}
                            </Link>
                            {text(g['description']) && (
                              <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                                {text(g['description'])}
                              </span>
                            )}
                          </span>
                          <span
                            className={cn(
                              chromeText.xs,
                              'erp-num shrink-0 rounded-full px-2 py-0.5 font-medium',
                              discount > 0
                                ? 'bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                                : 'bg-surface-200 text-ink2',
                            )}
                          >
                            {formatPercent(discount, 2)} off
                          </span>
                        </li>
                      );
                    })}
                  </ErpGrid>
                  <CappedNote
                    shown={groupRows.length}
                    total={groups.data?.total}
                    one="group"
                    className="px-1.5 pt-1.5"
                  />
                </>
              )}
            </ErpSection>
          )}
        </ErpColumns>
      </ErpStack>
      {doubles && <DoublesSheet onClose={() => setDoubles(false)} />}
    </ErpPage>
  );
}
