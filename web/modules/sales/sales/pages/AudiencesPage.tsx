import { useCallback, useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  FilterIcon,
  LayoutGridIcon,
  PercentIcon,
  PlusIcon,
  Rows3Icon,
  ShapesIcon,
  UsersIcon,
  UsersRoundIcon,
} from 'lucide-react';
import { EmptyState, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatMoney, formatPercent, readTimeOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useCustomFields } from '@erp/hooks/useRoleView';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatTile } from '@erp/components/charts/StatParts';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import {
  ErpColumns,
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
} from '@erp/components/PageKit';
import {
  LoadFailed as SectionLoadFailed,
  NoMatches,
  noMatchesEmpty,
  SearchField,
} from '@erp/components/HubParts';
import { RefreshButton } from '@erp/components/RefreshButton';
import { KpiStrip, KpiStripSkeleton, LoadFailed, SeeAll } from '@erp/components/CommerceBlocks';
import { ungrouped } from '../lib/audiences';
import { loadGroups, loadSegments } from '../lib/audiencesLoad';
import { num, text } from '../lib/documents';
import {
  GroupRow,
  isActiveGroup,
  isActiveSegment,
  segmentPath,
  SegmentCard,
  segmentColumns,
  sortSegments,
} from '../components/AudienceParts';
import { FootNote, HeaderNote } from '../components/layout';

const SEGMENT_VIEWS = ['cards', 'table'] as const;
const FILTERS = ['all', 'empty', 'problems'] as const;
type Filter = (typeof FILTERS)[number];
type SegmentView = (typeof SEGMENT_VIEWS)[number];

/**
 * `/erp/sales/audiences`: customer groups and segments side by side
 * (linear-erp `CustomerGroupsContent`, `CustomerSegmentsContent`): each
 * group's standing discount and how many customers are in it, and each
 * segment's size, value, rules, and recommended actions.
 */
export default function AudiencesPage() {
  const can = useErpCan();
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const own = useCustomFields('Customer');
  const money = useCallback((value: number) => formatMoney(value, currency), [currency]);
  const groupsOn = can('customer_groups:view');
  const segmentsOn = can('customer_segments:view');
  const customersOn = can('customers:view');
  const [query, setQuery] = useQueryText('q');
  const [filter, setFilter] = useQueryParam<Filter>('filter', 'all', { allowed: FILTERS });
  const term = query.trim().toLowerCase();
  const filtersOn = Boolean(term || filter !== 'all');
  const clearFilters = () => {
    setQuery('');
    setFilter(null);
  };
  const [showInactive, setShowInactive] = useScreenPref<boolean>('showInactive', true);
  const [segmentView, setSegmentView] = useViewMode<SegmentView>(
    SEGMENT_VIEWS,
    'cards',
    'segmentView',
  );
  const groups = useErpResource(
    groupsOn ? `entity:CustomerGroup:sales-audiences:${customersOn}` : null,
    (signal) => loadGroups(signal, customersOn),
  );
  const segments = useErpResource(
    segmentsOn ? 'entity:CustomerSegment:sales-audiences' : null,
    loadSegments,
  );
  const totalCustomers = groups.data?.customers ?? 0;
  const groupRows = useMemo(
    () =>
      (groups.data?.groups ?? []).map((group, i) => ({
        group,
        members: groups.data?.members[i] ?? 0,
      })),
    [groups.data],
  );
  const countsComplete =
    totalCustomers >= 0 && !groups.data?.truncated && groupRows.every((row) => row.members >= 0);
  const outside =
    groups.data?.outside ??
    (countsComplete
      ? ungrouped(
          totalCustomers,
          groupRows.map((row) => row.members),
        )
      : null);
  const activeGroups = groupRows.filter((row) => isActiveGroup(row.group));
  const bestDiscount = Math.max(
    0,
    ...activeGroups.map((row) => num(row.group['discount_percentage'])),
  );
  const shownGroups = (showInactive ? groupRows : activeGroups).filter(
    ({ group, members }) =>
      (!term || text(group['name']).toLowerCase().includes(term)) &&
      (filter !== 'empty' || members === 0),
  );
  const [segmentSort, setSegmentSort] = useQueryParam('sort', '');
  const segmentRows = useMemo(() => segments.data?.items ?? [], [segments.data]);
  const shownSegments = segmentRows.filter(
    (row) =>
      (showInactive || isActiveSegment(row)) &&
      (!term ||
        [row['name'], row['code']].some((value) => text(value).toLowerCase().includes(term))) &&
      (filter !== 'problems' || Boolean(text(row['refresh_problem']))) &&
      (filter !== 'empty' || num(row['customer_count']) === 0),
  );
  const segmented = segmentRows.reduce((sum, s) => sum + num(s['customer_count']), 0);
  const topSegment = Math.max(1, ...segmentRows.map((s) => num(s['customer_count'])));
  const hiddenCount =
    groupRows.length -
    activeGroups.length +
    segmentRows.filter((row) => !isActiveSegment(row)).length;
  const columns = useMemo(() => segmentColumns(money), [money]);
  const sortedSegments = sortSegments(shownSegments, segmentSort);
  const groupCreate = can('customer_groups:create');
  const segmentCreate = can('customer_segments:create');
  const newGroupPath = `${erpModulePath('sales', 'customer-groups')}?new=1`;
  const newSegmentPath = `${erpModulePath('sales', 'customer-segments')}?new=1`;
  const newGroup = groupCreate ? (
    <ButtonLink to={newGroupPath} icon={<PlusIcon className="size-3.5" />}>
      New group
    </ButtonLink>
  ) : undefined;
  const newSegment = segmentCreate ? (
    <ButtonLink to={newSegmentPath} icon={<PlusIcon className="size-3.5" />}>
      New segment
    </ButtonLink>
  ) : undefined;
  const showAll = () => setShowInactive(true);
  const inactiveSegments = filtersOn
    ? {
        onClear: clearFilters,
        clearLabel: 'Clear filters',
        icon: <ShapesIcon />,
        title: 'No matching segments',
        hint: 'Try another name, code or filter.',
      }
    : {
        onClear: showAll,
        clearLabel: 'Show inactive',
        icon: <ShapesIcon />,
        title: 'No active segments',
        hint: 'Every segment is inactive; show inactive segments to see them.',
      };

  return (
    <ErpPage
      size="large"
      icon={FilterIcon}
      eyebrow="Sales"
      title="Groups and segments"
      description="Who gets a standing discount, and how customers cluster by what they buy."
      actions={
        <>
          <RefreshButton
            loading={groups.loading || segments.loading}
            onClick={() => {
              groups.reload();
              segments.reload();
            }}
            updatedAt={[readTimeOf(groups), readTimeOf(segments)]}
          />
          {groupCreate ? (
            <>
              <NewButton noun="group" to={newGroupPath} />
              {newSegment}
            </>
          ) : (
            segmentCreate && <NewButton noun="segment" to={newSegmentPath} />
          )}
        </>
      }
    >
      <ErpStack>
        {groups.error && (
          <LoadFailed
            what="customer groups"
            error={groups.error}
            onRetry={groups.reload}
            quiet={groups.data !== undefined}
          />
        )}
        {segments.error && (
          <LoadFailed
            what="segments"
            error={segments.error}
            onRetry={segments.reload}
            quiet={segments.data !== undefined}
          />
        )}
        {(groupsOn && !groups.data && !groups.error) ||
        (segmentsOn && !segments.data && !segments.error) ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <KpiStrip label="Audience figures" busy={groups.loading || segments.loading}>
            {groupsOn && groups.data && (
              <StatTile
                label="Active groups"
                value={formatCount(activeGroups.length)}
                hint={`${formatCount(groupRows.length)} in all`}
                icon={UsersRoundIcon}
                to={erpModulePath('sales', 'customer-groups')}
              />
            )}
            {groupsOn && groups.data && (
              <StatTile
                label="Customers in a group"
                value={outside === null ? '—' : formatCount(Math.max(0, totalCustomers - outside))}
                hint={
                  outside === null
                    ? 'Some member counts are unavailable'
                    : `${formatCount(outside)} in none`
                }
                icon={UsersIcon}
              />
            )}
            {groupsOn && groups.data && (
              <StatTile
                label="Best group discount"
                value={formatPercent(bestDiscount, 2)}
                icon={PercentIcon}
              />
            )}
            {segmentsOn && segments.data && (
              <StatTile
                label="Segments"
                value={formatCount(segmentRows.length)}
                hint={countOf(segmented, 'membership')}
                icon={ShapesIcon}
                to={erpModulePath('sales', 'customer-segments')}
              />
            )}
          </KpiStrip>
        )}

        <ErpToolbar
          label="Audience options"
          print="params"
          start={
            <>
              <SearchField
                label="Find groups or segments"
                value={query}
                onChange={setQuery}
                className="w-full max-w-xs"
                slashFocus
              />
              <select
                className={INPUT_CLS}
                aria-label="Audience filter"
                value={filter}
                onChange={(event) => setFilter(event.target.value as Filter)}
              >
                <option value="all">All audiences</option>
                <option value="empty">No members</option>
                {segmentsOn && <option value="problems">Segment refresh problems</option>}
              </select>
              {segmentsOn && (
                <select
                  className={INPUT_CLS}
                  aria-label="Sort segments"
                  value={segmentSort}
                  onChange={(event) => setSegmentSort(event.target.value || null)}
                >
                  <option value="">Most customers</option>
                  <option value="name">Name A–Z</option>
                  <option value="-name">Name Z–A</option>
                  <option value="-customers">Customers, high to low</option>
                  <option value="customers">Customers, low to high</option>
                  <option value="-ltv">Highest lifetime value</option>
                  <option value="ltv">Lowest lifetime value</option>
                  <option value="-orders">Most orders</option>
                  <option value="orders">Fewest orders</option>
                </select>
              )}
              {!showInactive && hiddenCount > 0 && (
                <HeaderNote>{`${formatCount(hiddenCount)} inactive hidden`}</HeaderNote>
              )}
              {(groups.data?.truncated || segments.data?.truncated) && (
                <HeaderNote>Some audiences could not be loaded</HeaderNote>
              )}
            </>
          }
          end={
            <ErpSwitch label="Show inactive" checked={showInactive} onChange={setShowInactive} />
          }
        />

        <ErpColumns
          template={
            groupsOn && segmentsOn && filter !== 'problems'
              ? 'minmax(0, 2fr) minmax(0, 3fr)'
              : 'minmax(0, 1fr)'
          }
        >
          {groupsOn && filter !== 'problems' && (
            <ErpSection
              title="Customer groups"
              icon={UsersRoundIcon}
              count={groups.data ? shownGroups.length : undefined}
              actions={<SeeAll to={erpModulePath('sales', 'customer-groups')}>Manage</SeeAll>}
              bodyClassName="p-1.5"
              landmark
              resetKeys={[showInactive]}
            >
              {groups.error && !groups.data ? (
                <SectionLoadFailed
                  title="Customer groups did not load"
                  onRetry={groups.reload}
                  bare
                  quiet
                />
              ) : groups.loading && !groups.data ? (
                <Skeleton className="m-1.5 h-32" />
              ) : shownGroups.length === 0 && groupRows.length > 0 && filtersOn ? (
                <NoMatches
                  onClear={clearFilters}
                  clearLabel="Clear filters"
                  title="No matching groups"
                  hint="Try another name or filter."
                  bare
                />
              ) : shownGroups.length === 0 && groupRows.length > 0 ? (
                <NoMatches
                  onClear={showAll}
                  clearLabel="Show inactive"
                  icon={<UsersRoundIcon />}
                  title="No active customer groups"
                  hint="Every customer group is inactive; show inactive groups to see them."
                  bare
                />
              ) : shownGroups.length === 0 ? (
                <EmptyState
                  className="py-6"
                  icon={<UsersRoundIcon />}
                  title="No customer groups"
                  hint="A group gives its members a standing discount; add one, then put customers in it."
                  action={newGroup}
                />
              ) : (
                <ul aria-label="Customer groups" className="flex flex-col gap-0.5">
                  {shownGroups.map(({ group, members }) => (
                    <li key={String(group.id)}>
                      <GroupRow group={group} members={members} totalCustomers={totalCustomers} />
                    </li>
                  ))}
                </ul>
              )}
              <FootNote className="px-1.5 pt-1">
                Put a customer in a group from their details; checkout takes the group’s discount
                off their prices.
              </FootNote>
            </ErpSection>
          )}

          {segmentsOn && (
            <ErpSection
              title="Segments"
              icon={ShapesIcon}
              count={segments.data ? shownSegments.length : undefined}
              actions={
                <>
                  <ViewToggle<SegmentView>
                    label="Show segments as"
                    value={segmentView}
                    onChange={setSegmentView}
                    options={[
                      { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
                      { value: 'table', label: 'Table', icon: Rows3Icon },
                    ]}
                  />
                  <SeeAll to={erpModulePath('sales', 'customer-segments')}>Manage</SeeAll>
                </>
              }
              bodyClassName="p-2"
              landmark
              resetKeys={[segmentView, showInactive]}
            >
              {segments.error && !segments.data ? (
                <SectionLoadFailed
                  title="Segments did not load"
                  onRetry={segments.reload}
                  bare
                  quiet
                />
              ) : segmentView === 'table' ? (
                <DataTable
                  label="Customer segments"
                  columns={columns}
                  rows={sortedSegments}
                  sort={segmentSort || undefined}
                  onSort={(next) => setSegmentSort(next ?? null)}
                  rowKey={(segment, i) => String(segment.id ?? i)}
                  loading={segments.loading && !segments.data}
                  failed={segments.error !== null}
                  onRowActivate={(segment) => void navigate(segmentPath(segment))}
                  empty={
                    segmentRows.length > 0
                      ? noMatchesEmpty(inactiveSegments)
                      : {
                          icon: <ShapesIcon />,
                          title: 'No segments',
                          hint: 'Name a segment, then set the rules: who spent how much, who stopped buying, who lives where.',
                          ...(newSegment ? { action: newSegment } : {}),
                        }
                  }
                />
              ) : segments.loading && !segments.data ? (
                <Skeleton className="h-40 w-full" />
              ) : shownSegments.length === 0 && segmentRows.length > 0 ? (
                <NoMatches {...inactiveSegments} bare />
              ) : shownSegments.length === 0 ? (
                <EmptyState
                  className="py-6"
                  icon={<ShapesIcon />}
                  title="No segments"
                  hint="Name a segment, then set the rules: who spent how much, who stopped buying, who lives where."
                  action={newSegment}
                />
              ) : (
                <ErpGrid as="ul" min="16rem" label="Customer segments">
                  {sortedSegments.map((segment) => (
                    <li key={String(segment.id)}>
                      <SegmentCard segment={segment} largest={topSegment} money={money} own={own} />
                    </li>
                  ))}
                </ErpGrid>
              )}
            </ErpSection>
          )}
        </ErpColumns>
      </ErpStack>
    </ErpPage>
  );
}
