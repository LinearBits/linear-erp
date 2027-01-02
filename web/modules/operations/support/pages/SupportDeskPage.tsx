import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  AlarmClockIcon,
  ArrowUpCircleIcon,
  FlameIcon,
  InboxIcon,
  LifeBuoyIcon,
  TimerIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
  SegmentedBarSvg,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { matchTerms } from '@erp/kit/termSearch';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpBoard } from '@erp/components/ErpBoard';
import { ErpPage } from '@erp/components/ErpPage';
import { FieldValue } from '@erp/components/FieldValue';
import { KpiRow, LoadFailed, SearchField, NoMatches } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { textOf } from '../lib/records';
import { resolutionClock, SLA_TONE } from '../lib/sla';
import {
  ageLabel,
  FINISHED_COLUMNS,
  needsAttention,
  resolveTimeLabel,
  STEP_DONE,
  SUPPORT_COLUMNS,
  SUPPORT_REFS,
  supportFields,
  supportKindsFor,
  supportMove,
  supportRecordPath,
  supportStats,
  supportStepPayload,
  type SupportKind,
  type SupportMove,
} from '../lib/supportBoard';
import { AssignedTo } from '../components/QueueRow';
import { StepSheet, useSupportStep } from '../components/StepSheet';
import { useNow } from '../components/useNow';

const ACTIVE_LIMIT = 200;
const DONE_LIMIT = 60;
const ACTIVE_STATUSES = ['open', 'pending'];
const DONE_STATUSES = ['resolved', 'closed'];
/** Every status the board reads, for the question of whether any record is archived. */
const ON_THE_BOARD = { status: { $in: [...ACTIVE_STATUSES, ...DONE_STATUSES] } };

const PRIORITY_FIELD: ErpEntityField = {
  key: 'priority',
  label: 'Priority',
  type: 'enum',
  options: [
    { value: 'low', label: 'Low', tone: 'neutral' },
    { value: 'normal', label: 'Normal', tone: 'neutral' },
    { value: 'high', label: 'High', tone: 'warn' },
    { value: 'urgent', label: 'Urgent', tone: 'bad' },
  ],
};

interface DeskTile {
  readonly label: string;
  readonly value: string;
  readonly hint: string;
  readonly icon: LucideIcon;
  readonly tone?: 'warn' | 'bad' | 'good' | undefined;
}

function DeskCard({
  record,
  kind,
  refs,
  currency,
  now,
}: {
  readonly record: ErpRecord;
  readonly kind: SupportKind;
  readonly refs: ReadonlyMap<string, string>;
  readonly currency: string | undefined;
  readonly now: number;
}) {
  const customer = textOf(record, 'customer_id');
  const assignee = textOf(record, 'assigned_to_id');
  const number = textOf(record, kind.numberField);
  const status = textOf(record, 'status');
  const clock = status === 'open' || status === 'pending' ? resolutionClock(record, now) : null;
  const tone = clock ? SLA_TONE[clock.state] : null;
  const age = ageLabel(record);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex items-center gap-1.5">
        {number && <span className={cn(chromeText.xs, 'font-mono text-ink3')}>{number}</span>}
        <span className="ms-auto">
          <FieldValue
            field={PRIORITY_FIELD}
            record={record}
            context={{ refLabels: refs, fallbackCurrency: currency }}
          />
        </span>
      </div>
      <Link
        to={supportRecordPath(kind, String(record.id))}
        className={cn(
          chromeText.sm,
          focusRing,
          'line-clamp-2 font-medium break-words text-ink hover:underline',
        )}
      >
        {textOf(record, 'subject') || `Untitled ${kind.noun.toLowerCase()}`}
      </Link>
      <p className={cn(chromeText.xs, 'flex flex-wrap gap-x-2 text-ink3')}>
        {customer && <span className="truncate">{refs.get(customer) ?? 'Customer'}</span>}
        {assignee && <AssignedTo name={refs.get(assignee) ?? 'Assigned'} />}
        {age && <span className="tabular-nums">{age}</span>}
      </p>
      {clock && tone && tone !== 'neutral' && (
        <Chip tone={tone} icon={null} className="self-start">
          {clock.label}
        </Chip>
      )}
    </div>
  );
}

/**
 * `/erp/support`: the support desk (linear-erp tickets and cases hubs) —
 * tickets or cases by status on a board; dragging one escalates, resolves
 * or closes it through the support functions.
 */
export default function SupportDeskPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const toast = useToast();
  const enabled = useErpBootstrap().data?.enabledModules;
  const kinds = supportKindsFor(enabled, can, 'view');
  const [kindParam, setKindParam] = useQueryParam('kind', '');
  const kind = kinds.find((k) => k.id === kindParam) ?? kinds[0];
  const [showFinished, setShowFinished] = useScreenPref<boolean>('showFinished', true);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const [assignee, setAssignee] = useState('');
  const now = useNow();

  const entity = kind?.entity ?? 'Ticket';
  const fields = kind ? [...supportFields(kind), 'updated_at', 'raw_payload'] : [];
  const active = useReviewResource(kind ? `entity:${entity}:desk:active` : null, (signal) =>
    listEntities(entity, {
      size: ACTIVE_LIMIT,
      sort: '-created_at',
      filter: { status: { $in: ACTIVE_STATUSES } },
      fields,
      signal,
    }),
  );
  const done = useReviewResource(kind ? `entity:${entity}:desk:done` : null, (signal) =>
    listEntities(entity, {
      size: DONE_LIMIT,
      sort: '-updated_at',
      filter: { status: { $in: DONE_STATUSES } },
      fields,
      signal,
    }),
  );
  const records = useMemo(
    () => [...(active.data?.items ?? []), ...(done.data?.items ?? [])],
    [active.data, done.data],
  );
  const refs = useRefLabels(SUPPORT_REFS, records);
  const assignees = [
    ...new Set(records.map((record) => textOf(record, 'assigned_to_id')).filter(Boolean)),
  ];
  const matches = matchTerms(query);
  const visible = records.filter((record) => {
    if (!showFinished && FINISHED_COLUMNS.has(textOf(record, 'status'))) return false;
    const assigned = textOf(record, 'assigned_to_id');
    const attention = needsAttention(record, now);
    return (
      (!assignee || (assignee === 'unassigned' ? !assigned : assigned === assignee)) &&
      (filter !== 'urgent' || attention.urgent) &&
      (filter !== 'stale' || attention.stale) &&
      matches(
        textOf(record, 'subject'),
        textOf(record, kind?.numberField ?? 'ticket_number'),
        refs.get(textOf(record, 'customer_id')) ?? '',
        refs.get(assigned) ?? '',
      )
    );
  });
  const clearFilters = () => {
    setQuery('');
    setFilter('');
    setAssignee('');
  };
  const stats = useMemo(() => supportStats(records, now), [records, now]);
  const loadingFirst = (active.loading && !active.data) || (done.loading && !done.data);
  const error = active.lastError ?? active.error ?? done.lastError ?? done.error;
  const failedFirst = Boolean(error) && records.length === 0;
  const reload = () => {
    active.reload();
    done.reload();
  };
  const mayMove = Boolean(
    kind && can(`${kind.resource}:edit`) && !error && !active.loading && !done.loading,
  );

  const runStep = async (record: ErpRecord, move: SupportMove, reason: string) => {
    const current = records.find((item) => item.id === record.id);
    if (!kind || !mayMove || !current || current['status'] !== record['status']) {
      throw new Error('This request has changed. Refresh the desk before moving it.');
    }
    await callErpFunction(kind.fns[move.step], supportStepPayload(record, reason));
    invalidateErpResources(`entity:${kind.entity}:`);
    toast.push(STEP_DONE[move.step], 'success');
  };
  const stepper = useSupportStep(runStep, 'Could not move it.');

  const onMove = (record: ErpRecord, to: string) => {
    const move = supportMove(textOf(record, 'status'), to);
    // The card's column follows the record, so a refused move leaves it where it was.
    return move ? stepper.start(record, move) : undefined;
  };

  const setKind = (id: string) => {
    clearFilters();
    setKindParam(id, { push: true });
  };

  const tiles: readonly DeskTile[] = [
    {
      label: 'Open',
      value: formatCount(stats.open),
      hint: 'Waiting for a first answer',
      icon: InboxIcon,
      tone: stats.open > 0 ? 'warn' : undefined,
    },
    {
      label: 'Escalated',
      value: formatCount(stats.escalated),
      hint: 'Handed up',
      icon: ArrowUpCircleIcon,
    },
    {
      label: 'High or urgent',
      value: formatCount(stats.urgent),
      hint: 'Still open',
      icon: FlameIcon,
      tone: stats.urgent > 0 ? 'bad' : undefined,
    },
    {
      label: 'Older than 2 days',
      value: formatCount(stats.stale),
      hint: 'Open or escalated',
      icon: AlarmClockIcon,
      tone: stats.stale > 0 ? 'bad' : undefined,
    },
    {
      label: 'Time to resolve',
      value: resolveTimeLabel(stats.medianResolveHours),
      hint: `Median of the latest ${formatCount(stats.resolved + stats.closed)} done`,
      icon: TimerIcon,
      tone: 'good',
    },
  ];

  const columns = SUPPORT_COLUMNS.filter(
    (column) => showFinished || !FINISHED_COLUMNS.has(column.id),
  ).map((column) => ({
    ...column,
    meta: FINISHED_COLUMNS.has(column.id)
      ? 'Most recent'
      : (active.data?.total ?? 0) > ACTIVE_LIMIT
        ? `Newest ${formatCount(ACTIVE_LIMIT)} shown`
        : undefined,
  }));

  if (!kind) {
    return (
      <ErpPage size="large" icon={LifeBuoyIcon} eyebrow="Support" title="Support desk">
        <EmptyState
          icon={<LifeBuoyIcon />}
          title="No support desk here"
          hint="Turn on help-desk tickets or customer cases for this workspace, or ask for access to them."
        />
      </ErpPage>
    );
  }

  const newHref = `${erpModulePath('support', kind.surface)}?new=1`;
  const mayCreate = can(`${kind.resource}:create`);
  const pendingNumber = stepper.pending ? textOf(stepper.pending.target, kind.numberField) : '';

  return (
    <ErpPage
      size="large"
      icon={LifeBuoyIcon}
      eyebrow="Support"
      title="Support desk"
      description={`${kind.label} by status. Drag a card, or use its Move menu, to escalate, resolve or close it.`}
      actions={
        <div className="inline-flex flex-wrap items-center gap-1 rounded-lg border border-edge/70 bg-panel2/50 p-0.5">
          <ButtonLink
            to={`${erpModulePath('support', 'queue')}${kind.id === 'cases' ? '?kind=cases' : ''}`}
            variant="quiet"
          >
            Queue by priority
          </ButtonLink>
          {mayCreate && <NewButton noun={kind.noun.toLowerCase()} to={newHref} />}
          <RefreshButton
            loading={active.loading || done.loading}
            onClick={reload}
            updatedAt={[active.updatedAt, done.updatedAt]}
          />
        </div>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Desk options"
          sticky
          start={
            <div className="flex flex-wrap items-center gap-2">
              {kinds.length > 1 && (
                <Segments
                  label="Desk"
                  options={kinds.map((k) => ({ value: k.id, label: k.label }))}
                  value={kind.id}
                  onChange={setKind}
                />
              )}
              <SearchField
                label="Search this desk"
                placeholder="Number, subject or name"
                value={query}
                onChange={setQuery}
              />
              <select
                aria-label="Needs attention"
                className={cn(INPUT_CLS, 'erp-select max-w-full')}
                value={filter}
                onChange={(event) => setFilter(event.target.value)}
              >
                <option value="">All priorities</option>
                <option value="urgent">High or urgent</option>
                <option value="stale">Older than 2 days</option>
              </select>
              <select
                aria-label="Assigned to"
                className={cn(INPUT_CLS, 'erp-select max-w-full')}
                value={assignee}
                onChange={(event) => setAssignee(event.target.value)}
              >
                <option value="">All assignees</option>
                <option value="unassigned">Unassigned</option>
                {assignees.map((id) => (
                  <option key={id} value={id}>
                    {refs.get(id) || id}
                  </option>
                ))}
              </select>
              {!loadingFirst && !failedFirst && records.length > 0 && (
                <div className="hidden items-center gap-1.5 rounded-full border border-edge/70 bg-panel2/50 px-2 py-0.5 sm:inline-flex">
                  <span className={cn(chromeText.xs, 'font-medium text-ink3')}>Desk load</span>
                  <SegmentedBarSvg
                    width={68}
                    height={5}
                    title="Normal vs urgent vs stale open items"
                    segments={[
                      { label: 'Normal', value: stats.load.normal, tone: 'good' },
                      { label: 'Urgent', value: stats.load.urgent, tone: 'warn' },
                      { label: 'Stale (>2d)', value: stats.load.stale, tone: 'bad' },
                    ]}
                  />
                </div>
              )}
            </div>
          }
          end={
            <ErpSwitch
              label="Resolved and closed"
              checked={showFinished}
              onChange={setShowFinished}
            />
          }
        />

        {error && <LoadFailed title="Could not load the desk" error={error} onRetry={reload} />}

        {loadingFirst ? (
          <KpiStripSkeleton count={tiles.length} />
        ) : (
          !error && (
            <KpiRow label="Desk figures" busy={active.loading || done.loading}>
              {tiles.map((t) => (
                <StatTile
                  key={t.label}
                  label={t.label}
                  value={t.value}
                  hint={t.hint}
                  icon={t.icon}
                  tone={t.tone}
                />
              ))}
            </KpiRow>
          )
        )}

        {!error &&
          ((active.data?.total ?? 0) > (active.data?.items.length ?? 0) ||
            (done.data?.total ?? 0) > (done.data?.items.length ?? 0)) && (
            <p className={cn(chromeText.sm, 'text-ink3')}>
              Figures and filters cover the most recent requests shown on this desk.
            </p>
          )}
        {!loadingFirst &&
          !failedFirst &&
          records.length > 0 &&
          visible.length === 0 &&
          (filter || assignee || query.trim()) && (
            <NoMatches
              title="No matching requests"
              hint="Try a different search or clear the filters."
              onClear={clearFilters}
            />
          )}
        {!failedFirst &&
          (!loadingFirst && records.length === 0 ? (
            <FirstVisitOrArchived
              entity={kind.entity}
              scope="desk"
              filter={ON_THE_BOARD}
              plural={kind.label.toLowerCase()}
              icon={LifeBuoyIcon}
              listPath={erpModulePath('support', kind.surface)}
              action={
                mayCreate && (
                  <NewButton noun={kind.noun.toLowerCase()} to={newHref} shortcut={false} />
                )
              }
            >
              <EmptyStatePresentational
                icon={LifeBuoyIcon}
                title={
                  mayCreate
                    ? `Create your first ${kind.noun.toLowerCase()}`
                    : `No ${kind.label.toLowerCase()} yet`
                }
                description="New requests land in Open, then move across the board as they are escalated, resolved or closed."
              >
                {mayCreate && (
                  <NewButton noun={kind.noun.toLowerCase()} to={newHref} shortcut={false} />
                )}
              </EmptyStatePresentational>
            </FirstVisitOrArchived>
          ) : (
            <PanelBoundary what="the board" resetKeys={[kind.id, showFinished]}>
              <ErpBoard
                label={`${kind.label} by status`}
                columns={columns}
                items={visible}
                itemKey={(record) => String(record.id)}
                columnOf={(record) => textOf(record, 'status')}
                loading={loadingFirst}
                emptyColumn="None"
                headingLevel={2}
                {...(mayMove && !stepper.stepping
                  ? {
                      onMove,
                      canMove: (record: ErpRecord, to: string) =>
                        supportMove(textOf(record, 'status'), to) !== null,
                    }
                  : {})}
                renderCard={(record) => (
                  <DeskCard record={record} kind={kind} refs={refs} currency={currency} now={now} />
                )}
              />
            </PanelBoundary>
          ))}
      </ErpStack>

      <StepSheet
        state={stepper.sheet}
        name={pendingNumber || kind.noun.toLowerCase()}
        subtitle={stepper.pending ? textOf(stepper.pending.target, 'subject') : undefined}
      />
    </ErpPage>
  );
}
