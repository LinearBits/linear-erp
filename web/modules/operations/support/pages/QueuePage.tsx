import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  AlarmClockIcon,
  GaugeIcon,
  HourglassIcon,
  InboxIcon,
  ListOrderedIcon,
  Rows3Icon,
  UserXIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatPercent } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, SeeAll } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import {
  ErpEmpty,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  dueFirst,
  inQueueView,
  QUEUE_LAYOUTS,
  QUEUE_VIEWS,
  queueTotals,
  queueView,
  type QueueView,
} from '../lib/queue';
import { PRIORITY_LABEL, priorityQueue, SLA_TARGETS, slaMetRate } from '../lib/sla';
import { textOf } from '../lib/records';
import {
  SUPPORT_REFS,
  supportFields,
  supportKindsFor,
  supportRecordPath,
} from '../lib/supportBoard';
import { PriorityDot, QueueRow, QueueSkeleton } from '../components/QueueRow';
import { useNow } from '../components/useNow';

const ACTIVE_LIMIT = 200;
const DONE_LIMIT = 100;

const VIEW_LABEL: Readonly<Record<QueueView, string>> = {
  all: 'Everything open',
  breached: 'Past target',
  due_soon: 'Due soon',
  unassigned: 'Unassigned',
};

const VIEW_EMPTY: Readonly<Record<QueueView, string>> = {
  all: 'Nothing is open right now.',
  breached: 'Nothing is past its target right now.',
  due_soon: 'Nothing is due soon right now.',
  unassigned: 'Everything open has someone on it.',
};

/** The first "Show" segment (Everything open), where focus lands once a view is cleared. */
const SHOW_FIRST = '[role="group"][aria-label="Show"] button';

type QueueLayout = (typeof QUEUE_LAYOUTS)[number];

const LAYOUT_OPTIONS: readonly ViewToggleOption<QueueLayout>[] = [
  { value: 'lanes', label: 'Lanes by priority', icon: Rows3Icon },
  { value: 'list', label: 'One list, due first', icon: ListOrderedIcon },
];

/**
 * `/erp/support/queue`: open and escalated tickets (or cases) in priority
 * lanes, each ordered by its resolution clock, so whoever picks up next takes
 * the one closest to missing its target.
 */
export default function QueuePage() {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const kinds = supportKindsFor(enabled, can, 'view');
  const navigate = useNavigate();
  const [kindParam, setKindParam] = useQueryParam('kind', '');
  const [showParam, setShowParam] = useQueryParam<string>('show', 'all');
  const [query, setQuery] = useQueryText('q');
  const [assignee, setAssignee] = useQueryParam('assignee', '');
  const kind = kinds.find((k) => k.id === kindParam) ?? kinds[0];
  const show = queueView(showParam);
  const [hideEmpty, setHideEmpty] = useScreenPref<boolean>('hideEmptyLanes', false);
  const [layout, setLayout] = useViewMode<QueueLayout>(QUEUE_LAYOUTS, 'lanes');
  const now = useNow();
  const entity = kind?.entity ?? 'Ticket';
  const fields = kind ? [...supportFields(kind), 'updated_at', 'raw_payload'] : [];

  const active = useErpResource(kind ? `entity:${entity}:support-queue:active` : null, (signal) =>
    listEntities(entity, {
      size: ACTIVE_LIMIT,
      sort: 'created_at',
      filter: { status: { $in: ['open', 'pending'] } },
      fields,
      signal,
    }),
  );
  const done = useErpResource(kind ? `entity:${entity}:support-queue:done` : null, (signal) =>
    listEntities(entity, {
      size: DONE_LIMIT,
      sort: '-updated_at',
      filter: { status: { $in: ['resolved', 'closed'] } },
      fields,
      signal,
    }),
  );
  const records = useMemo(() => active.data?.items ?? [], [active.data]);
  const refs = useRefLabels(SUPPORT_REFS, records);
  const search = query.trim().toLocaleLowerCase();
  const assignees = useMemo(() => {
    const names = new Map<string, string>();
    for (const record of records) {
      const id = textOf(record, 'assigned_to_id');
      const name = refs.get(id);
      if (id && name) names.set(id, name);
    }
    return [...names].sort(([, a], [, b]) => a.localeCompare(b));
  }, [records, refs]);
  const matching = useMemo(
    () =>
      records.filter((record) => {
        const owner = textOf(record, 'assigned_to_id');
        if (assignee && owner !== assignee) return false;
        if (!search) return true;
        return [
          textOf(record, 'subject'),
          textOf(record, kind?.numberField ?? ''),
          refs.get(textOf(record, 'customer_id')),
          refs.get(owner),
        ].some((value) => value?.toLocaleLowerCase().includes(search));
      }),
    [records, refs, kind, search, assignee],
  );
  const lanes = useMemo(() => priorityQueue(matching, now), [matching, now]);
  const totals = useMemo(() => queueTotals(lanes), [lanes]);
  const shownLanes = useMemo(
    () =>
      lanes
        .map((lane) => ({ lane, items: lane.items.filter((item) => inQueueView(item, show)) }))
        .filter(({ items }) => !hideEmpty || items.length > 0),
    [lanes, show, hideEmpty],
  );
  const listItems = useMemo(() => dueFirst(lanes, show), [lanes, show]);
  const metRate = useMemo(() => slaMetRate(done.data?.items ?? [], now), [done.data, now]);
  const loadingFirst = active.loading && !active.data;
  const rowsInOrder = useMemo(
    () => (layout === 'list' ? listItems : shownLanes.flatMap(({ items }) => items)),
    [layout, listItems, shownLanes],
  );
  const { rowProps } = useListCursor(rowsInOrder, (item) => String(item.record.id), {
    onOpen: (item) => {
      if (kind) void navigate(supportRecordPath(kind, String(item.record.id)));
    },
    enabled: Boolean(kind),
  });

  if (!kind) {
    return (
      <ErpPage size="large" icon={ListOrderedIcon} eyebrow="Support" title="Queue">
        <EmptyState
          icon={<ListOrderedIcon />}
          title="No support queue here"
          hint="Turn on help-desk tickets or customer cases for this workspace, or ask for access to them."
        />
      </ErpPage>
    );
  }

  const listPath = erpModulePath('support', kind.surface);
  const deskPath = `${erpModulePath('support')}${kind.id === 'cases' ? '?kind=cases' : ''}`;
  const queuePath = erpModulePath('support', 'queue');
  const everythingOpenPath = kindParam === kind.id ? `${queuePath}?kind=${kind.id}` : queuePath;
  const settled = !active.error && !loadingFirst;
  const failedFirst = Boolean(active.error) && !active.data;
  const viewCount: Readonly<Record<QueueView, number>> = {
    all: totals.open,
    breached: totals.breached,
    due_soon: totals.dueSoon,
    unassigned: totals.unassigned,
  };
  const nothingShown =
    layout === 'lanes'
      ? shownLanes.every(({ items }) => items.length === 0)
      : listItems.length === 0;
  const filtered = Boolean(search || assignee);
  const clear = () => {
    setQuery('');
    setShowParam(null, { push: true, resets: ['assignee', 'q'] });
  };

  const seeAll = (to: string, what: string) => (
    <SeeAll to={to} accessibleLabel={`See all ${what}`}>
      See all
    </SeeAll>
  );

  return (
    <ErpPage
      size="large"
      icon={ListOrderedIcon}
      eyebrow="Support"
      title="Queue"
      description={`Open ${kind.label.toLowerCase()} by priority, the one closest to missing its resolution target first.`}
      actions={
        <>
          <RecordAutomationBar entity={entity} />
          <RefreshButton
            loading={active.loading || done.loading}
            onClick={() => {
              active.reload();
              done.reload();
            }}
            updatedAt={[active.updatedAt, done.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Queue options"
          sticky
          start={
            <>
              {kinds.length > 1 && (
                <Segments
                  label="Desk"
                  options={kinds.map((k) => ({ value: k.id, label: k.label }))}
                  value={kind.id}
                  onChange={(id) => setKindParam(id === kinds[0]?.id ? null : id, { push: true })}
                />
              )}
              <SearchField
                label="Search queue"
                placeholder="Subject, number or name"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                slashFocus
                className="w-56 max-w-full"
              />
              {(assignees.length > 0 || assignee) && (
                <select
                  aria-label="Assigned to"
                  value={assignee}
                  onChange={(event) => setAssignee(event.target.value, { push: true })}
                  className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                >
                  <option value="">All assignees</option>
                  {assignee && !assignees.some(([id]) => id === assignee) && (
                    <option value={assignee}>Selected assignee</option>
                  )}
                  {assignees.map(([id, name]) => (
                    <option key={id} value={id}>
                      {name}
                    </option>
                  ))}
                </select>
              )}
              <Segments<QueueView>
                label="Show"
                options={QUEUE_VIEWS.map((value) => ({
                  value,
                  label: VIEW_LABEL[value],
                  count: viewCount[value],
                  tone: value === 'breached' && totals.breached > 0 ? ('bad' as const) : undefined,
                }))}
                value={show}
                onChange={(next) => setShowParam(next, { push: true })}
              />
            </>
          }
          end={
            <>
              {layout === 'lanes' && (
                <ErpSwitch label="Hide empty lanes" checked={hideEmpty} onChange={setHideEmpty} />
              )}
              <ViewToggle
                label="Queue layout"
                options={LAYOUT_OPTIONS}
                value={layout}
                onChange={setLayout}
              />
            </>
          }
        />

        {loadingFirst ? (
          <KpiStripSkeleton count={5} />
        ) : (
          !failedFirst && (
            <KpiRow label="Queue figures" busy={active.loading || done.loading}>
              <StatTile
                label="Open"
                icon={InboxIcon}
                value={formatCount(totals.open)}
                hint={
                  (active.data?.total ?? 0) > ACTIVE_LIMIT
                    ? `Oldest ${formatCount(ACTIVE_LIMIT)} of ${formatCount(active.data?.total ?? 0)}`
                    : 'Open or escalated'
                }
                to={show === 'all' || filtered ? undefined : everythingOpenPath}
              />
              <StatTile
                label="Past target"
                icon={AlarmClockIcon}
                value={formatCount(totals.breached)}
                hint="Resolution target missed"
                tone={totals.breached > 0 ? 'bad' : 'good'}
              />
              <StatTile
                label="Due soon"
                icon={HourglassIcon}
                value={formatCount(totals.dueSoon)}
                hint="Under a quarter of the target left"
                tone={totals.dueSoon > 0 ? 'warn' : 'neutral'}
              />
              <StatTile
                label="Unassigned"
                icon={UserXIcon}
                value={formatCount(totals.unassigned)}
                hint="Nobody on it yet"
                tone={totals.unassigned > 0 ? 'warn' : 'neutral'}
              />
              <StatTile
                label="Met target"
                icon={GaugeIcon}
                value={metRate === null ? '—' : formatPercent(metRate, 0)}
                hint={
                  done.error && !done.data
                    ? 'The resolved ones could not load'
                    : `Of the latest ${formatCount(done.data?.items.length ?? 0)} resolved`
                }
                tone={
                  metRate === null
                    ? 'neutral'
                    : metRate >= 90
                      ? 'good'
                      : metRate >= 70
                        ? 'warn'
                        : 'bad'
                }
              />
            </KpiRow>
          )
        )}

        {active.error && (
          <LoadFailed
            title="The queue could not load"
            error={active.error}
            onRetry={active.reload}
          />
        )}

        {failedFirst ? null : loadingFirst ? (
          <QueueSkeleton />
        ) : settled && records.length === 0 ? (
          <ErpEmpty
            className="py-7"
            icon={<InboxIcon />}
            title="The queue is clear"
            hint={`No open ${kind.label.toLowerCase()}. New requests land here by priority.`}
            action={
              <ButtonLink to={deskPath} variant="ghost">
                Open the support desk
              </ButtonLink>
            }
          />
        ) : settled && nothingShown ? (
          <NoMatches
            icon={<InboxIcon />}
            title="Nothing matches this view"
            hint={filtered ? 'Try another search or assignee.' : VIEW_EMPTY[show]}
            clearLabel="Show everything open"
            onClear={clear}
            focusAfterClear={SHOW_FIRST}
          />
        ) : layout === 'list' ? (
          <ErpSection
            id="due-first"
            title="Due first"
            landmark
            resetKeys={[kind.id, show, search, assignee]}
            count={listItems.length}
            description="Every priority in one list, the one closest to missing its resolution target first."
            actions={seeAll(listPath, kind.label.toLowerCase())}
          >
            <ol className="flex flex-col p-1">
              {listItems.map((item) => (
                <QueueRow
                  key={String(item.record.id)}
                  item={item}
                  kind={kind}
                  refs={refs}
                  showPriority
                  cursor={rowProps(String(item.record.id))}
                />
              ))}
            </ol>
          </ErpSection>
        ) : (
          shownLanes.map(({ lane, items }) => {
            const target = SLA_TARGETS[lane.priority];
            return (
              <ErpSection
                key={lane.priority}
                id={`lane-${lane.priority}`}
                landmark
                resetKeys={[kind.id, show, search, assignee]}
                title={
                  <span className="inline-flex items-center gap-1.5">
                    <PriorityDot priority={lane.priority} />
                    {PRIORITY_LABEL[lane.priority]}
                  </span>
                }
                count={items.length}
                description={[
                  lane.breached > 0 && `${formatCount(lane.breached)} past target`,
                  lane.dueSoon > 0 && `${formatCount(lane.dueSoon)} due soon`,
                  `Reply in ${formatCount(target.respond)} h · resolve in ${formatCount(target.resolve)} h`,
                ]
                  .filter(Boolean)
                  .join(' · ')}
                actions={seeAll(
                  `${listPath}?f.priority=${lane.priority}`,
                  `${PRIORITY_LABEL[lane.priority].toLowerCase()} priority`,
                )}
              >
                {items.length === 0 ? (
                  <p className={cn(chromeText.xs, 'px-3 py-2.5 text-ink3')}>
                    {lane.items.length === 0 ? 'Nothing waiting.' : 'Nothing matches this view.'}
                  </p>
                ) : (
                  <ol className="flex flex-col p-1">
                    {items.map((item) => (
                      <QueueRow
                        key={String(item.record.id)}
                        item={item}
                        kind={kind}
                        refs={refs}
                        cursor={rowProps(String(item.record.id))}
                      />
                    ))}
                  </ol>
                )}
              </ErpSection>
            );
          })
        )}
        <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2 gap-y-1 text-ink3')}>
          <span>
            Clocks use the service policy stored with each request. The priority targets shown are
            the defaults for requests without a policy.
          </span>
          <LogicFlowInlineLink
            target={{ kind: 'rule', id: 'support.sla_policy', title: 'Support SLA policy' }}
          >
            View SLA rule flow
          </LogicFlowInlineLink>
        </p>
      </ErpStack>
    </ErpPage>
  );
}
