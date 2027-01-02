import { useDeferredValue, useMemo, useState } from 'react';
import { KanbanSquareIcon, ScrollTextIcon, Table2Icon } from 'lucide-react';
import { Btn, EmptyStatePresentational, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatTile } from '@erp/components/charts/StatParts';
import { ErpBoard, type ErpBoardColumn } from '@erp/components/ErpBoard';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { LoadFailed as BoardLoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { KpiStrip, KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import {
  DEADLINES,
  deadlineFor,
  type Deadline,
  invoicedRate,
  moveAction,
  parseDocumentMetrics,
  PIPELINE_KINDS,
  PIPELINES,
  statusOf,
  stageAmounts,
  visibleStages,
  winRate,
  type PipelineKind,
} from '../lib/pipeline';
import { actionDoneText } from '@erp/components/entityActions';
import { errorText, percent } from '../lib/format';
import { PipelineCard } from '../components/PipelineCard';
import { actionConfirmTitle } from '@erp/kit/actionRules';
import './pipeline.css';

/** Cards loaded per column; the column says how many there are in all. */
const CARD_LIMIT = 30;
const CLOSED: readonly ('0' | '1')[] = ['0', '1'];

interface StageCards {
  readonly stage: string;
  readonly items: readonly ErpRecord[];
  readonly total: number;
}

interface PendingMove {
  readonly record: ErpRecord;
  readonly action: ErpEntityAction;
}

/**
 * `/erp/sales/pipeline`: quotations or sales orders as a board by status
 * (linear-erp's quotation and order lists, as a kanban). Dragging a card, or
 * choosing a column from its menu, runs the lifecycle step behind that move.
 */
export default function PipelinePage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const ordersAllowed = can('sales_orders:view');
  const [requested, setBoard] = useQueryParam<PipelineKind>('board', 'quotations', {
    allowed: PIPELINE_KINDS,
  });
  const kind: PipelineKind = requested !== 'orders' || ordersAllowed ? requested : 'quotations';
  const [closed, setClosed] = useQueryParam<'0' | '1'>('closed', '0', { allowed: CLOSED });
  const showClosed = closed === '1';
  const [query, setQuery] = useQueryText('q');
  const deferred = useDeferredValue(query.trim());
  const search = query.trim() ? deferred : '';
  const [deadline, setDeadline] = useQueryParam<Deadline>('deadline', 'all', {
    allowed: DEADLINES,
  });
  const spec = PIPELINES[kind];
  const noun = kind === 'quotations' ? 'quotation' : 'sales order';
  const today = localIsoDay();
  const [pending, setPending] = useState<PendingMove | null>(null);
  const [busy, setBusy] = useState(false);
  const [showDates, setShowDates] = useScreenPref<boolean>('cardDates', true);
  const [paging, setPaging] = useState<{ scope: string; stage: string; page: number } | null>(null);

  const metrics = useErpResource(`sales:pipeline:${kind}:metrics`, async (signal) =>
    parseDocumentMetrics(await callErpFunction<unknown>(spec.metricsFunction, {}, signal)),
  );
  const scope = `entity:${spec.entity}:pipeline:${JSON.stringify(search)}`;
  const loadStage = async (
    stage: string,
    page: number,
    signal: AbortSignal,
  ): Promise<StageCards> => {
    const result = await listEntities(spec.entity, {
      filter: { status: stage },
      q: search || undefined,
      searchFields: [spec.numberField, 'customer_name'],
      sort: spec.sort,
      page,
      size: CARD_LIMIT,
      fields: spec.fields,
      signal,
    });
    return { stage, items: result.items, total: result.total };
  };
  // Closed stages still count toward the ratios even when hidden.
  const board = useErpResource(scope, (signal) =>
    Promise.all(spec.stages.map((stage) => loadStage(stage.id, 1, signal))),
  );
  const stagesShown = useMemo(() => visibleStages(spec, showClosed), [spec, showClosed]);
  const pageTotal = board.data?.find((column) => column.stage === paging?.stage)?.total;
  const requestedPage =
    paging?.scope === scope &&
    pageTotal !== undefined &&
    pageTotal > (paging.page - 1) * CARD_LIMIT &&
    stagesShown.some((stage) => stage.id === paging.stage)
      ? paging
      : null;
  const extra = useErpResource(
    requestedPage ? `${scope}:${requestedPage.stage}:${requestedPage.page}` : null,
    (signal) =>
      requestedPage
        ? loadStage(requestedPage.stage, requestedPage.page, signal)
        : Promise.resolve(null),
  );

  const byStage = new Map((board.data ?? []).map((column) => [column.stage, column]));
  const activePage =
    requestedPage && extra.data && extra.data.total > (requestedPage.page - 1) * CARD_LIMIT
      ? requestedPage
      : null;
  if (activePage && extra.data?.stage === activePage.stage)
    byStage.set(activePage.stage, extra.data);
  const counts = useMemo(
    () => Object.fromEntries((board.data ?? []).map((column) => [column.stage, column.total])),
    [board.data],
  );
  const loaded = stagesShown.flatMap((stage) => byStage.get(stage.id)?.items ?? []);
  const items =
    deadline === 'all'
      ? loaded
      : loaded.filter((item) => deadlineFor(spec, item, today) === deadline);
  const dueCount = (filter: Deadline) =>
    loaded.filter((item) => deadlineFor(spec, item, today) === filter).length;
  const columns: ErpBoardColumn[] = stagesShown.map((stage) => {
    const column = byStage.get(stage.id);
    const visible = items.filter((item) => statusOf(item) === stage.id);
    const shown = visible.length;
    const total = column?.total ?? 0;
    const offset =
      activePage?.stage === stage.id && extra.data ? (activePage.page - 1) * CARD_LIMIT : 0;
    return {
      id: stage.id,
      title: stage.title,
      tone: stage.tone,
      meta: column
        ? [
            stageAmounts(visible, currency),
            deadline !== 'all'
              ? `${formatCount(shown)} of ${formatCount(total)}`
              : total > shown
                ? `${formatCount(offset + 1)}–${formatCount(offset + shown)} of ${formatCount(total)}`
                : '',
          ]
            .filter(Boolean)
            .join(' · ')
        : undefined,
    };
  });

  const allowedMove = (record: ErpRecord, stage: string) => {
    if (busy) return false;
    const action = moveAction(spec, record, stage);
    return action !== null && can(action.permission ?? `${spec.resource}:edit`);
  };

  const run = async ({ record, action }: PendingMove) => {
    setBusy(true);
    try {
      const result = await action.run(record, {});
      toast.push(actionDoneText(action, result), 'success');
      invalidateErpResources(`entity:${spec.entity}:`);
      invalidateErpResources('sales:pipeline:');
      if (action.id === 'convert') invalidateErpResources('entity:SalesOrder:');
      if (action.id === 'invoice') invalidateErpResources('entity:Invoice:');
      setPending(null);
    } catch (err) {
      toast.push(errorText(err, 'That step did not go through.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const onMove = (record: ErpRecord, stage: string) => {
    const action = moveAction(spec, record, stage);
    if (!action || !allowedMove(record, stage)) return;
    if (action.confirm) setPending({ record, action });
    else void run({ record, action });
  };

  const m = metrics.data;
  const lost = (counts['rejected'] ?? 0) + (counts['expired'] ?? 0) + (counts['cancelled'] ?? 0);
  const amount = m?.currencies.length
    ? m.currencies.map((code) => formatMoney(m.amounts?.[code] ?? m.amount, code)).join(' · ')
    : formatMoney(m?.amount ?? 0, currency);
  const loading = board.loading && !board.data;
  const onBoard = Object.values(counts).reduce((sum, n) => sum + n, 0);
  const mayCompose = can('quotations:create');

  return (
    <ErpPage
      size="large"
      icon={KanbanSquareIcon}
      eyebrow="Sales"
      title="Pipeline"
      description="Quotations and sales orders by stage. Drag a card, or pick a stage from its menu, to run that step; the server checks every move."
      actions={
        <>
          <RecordAutomationBar entity={spec.entity} />
          <RefreshButton
            loading={board.loading || metrics.loading || extra.loading}
            onClick={() => {
              board.reload();
              metrics.reload();
              if (requestedPage) extra.reload();
            }}
            updatedAt={[board.updatedAt, metrics.updatedAt]}
          />
          {mayCompose && <NewButton noun="document" to={erpModulePath('sales', 'compose')} />}
        </>
      }
    >
      <ErpStack className="erp-sales-pipeline">
        <ErpToolbar
          label="Board options"
          sticky
          start={
            <>
              {ordersAllowed && (
                <Segments<PipelineKind>
                  label="Board"
                  value={kind}
                  onChange={(next) => setBoard(next, { push: true })}
                  options={[
                    { value: 'quotations', label: 'Quotations' },
                    { value: 'orders', label: 'Sales orders' },
                  ]}
                />
              )}
              <Segments<'open' | 'all'>
                label="Stages"
                value={showClosed ? 'all' : 'open'}
                onChange={(next) => setClosed(next === 'all' ? '1' : null, { push: true })}
                options={[
                  { value: 'open', label: 'Open stages' },
                  {
                    value: 'all',
                    label: lost ? `All stages · ${formatCount(lost)} closed` : 'All stages',
                  },
                ]}
              />
              <SearchField
                value={query}
                onChange={setQuery}
                label="Find by number or customer"
                className="w-full max-w-xs"
                slashFocus
              />
              <Segments<Deadline>
                label="Deadlines on loaded cards"
                value={deadline}
                onChange={(next) => setDeadline(next, { push: true })}
                options={[
                  { value: 'all', label: 'All dates' },
                  { value: 'overdue', label: `Overdue · ${dueCount('overdue')}` },
                  { value: 'soon', label: `Due within 3 days · ${dueCount('soon')}` },
                ]}
              />
            </>
          }
          end={
            <>
              <ErpSwitch label="Dates on cards" checked={showDates} onChange={setShowDates} />
              <ButtonLink
                to={erpModulePath('sales', spec.surface)}
                variant="quiet"
                icon={<Table2Icon className="size-3.5" />}
              >
                Table view
              </ButtonLink>
            </>
          }
        />

        {metrics.error && (
          <LoadFailed
            what="the figures"
            error={metrics.error}
            onRetry={metrics.reload}
            quiet={m !== undefined}
          />
        )}
        {!m ? (
          !metrics.error && <KpiStripSkeleton />
        ) : kind === 'quotations' ? (
          <KpiStrip label="Quotation figures" busy={metrics.loading}>
            <StatTile
              label="Quotations"
              value={formatCount(m.total)}
              hint={`${formatCount(m.pending)} draft or sent`}
            />
            <StatTile
              label="Won"
              value={formatCount(m.positive)}
              hint="Accepted or converted"
              tone="good"
            />
            <StatTile
              label={search ? 'Matches' : 'Win rate'}
              value={search ? formatCount(onBoard) : percent(winRate(counts))}
              hint={search ? 'Across all stages' : 'Of quotations decided'}
            />
            <StatTile label="Pipeline value" value={amount} hint="Excludes lost and cancelled" />
          </KpiStrip>
        ) : (
          <KpiStrip label="Sales order figures" busy={metrics.loading}>
            <StatTile
              label="Sales orders"
              value={formatCount(m.total)}
              hint={`${formatCount(m.pending)} awaiting confirmation`}
              tone={m.pending > 0 ? 'warn' : 'neutral'}
            />
            <StatTile
              label="In progress"
              value={formatCount(m.positive)}
              hint="Confirmed or processing"
            />
            <StatTile
              label={search ? 'Matches' : 'Invoiced'}
              value={search ? formatCount(onBoard) : percent(invoicedRate(counts))}
              hint={search ? 'Across all stages' : 'Of orders not cancelled'}
              tone="good"
            />
            <StatTile label="Order value" value={amount} hint="Excludes cancelled" />
          </KpiStrip>
        )}

        {requestedPage && extra.error && (
          <LoadFailed what="that page" error={extra.error} onRetry={extra.reload} quiet />
        )}
        {stagesShown.some(
          (stage) =>
            (byStage.get(stage.id)?.total ?? 0) > CARD_LIMIT || activePage?.stage === stage.id,
        ) && (
          <div className="flex flex-wrap items-center gap-2" aria-label="Stage pages" role="group">
            {stagesShown.map((stage) => {
              const column = byStage.get(stage.id);
              const page = activePage?.stage === stage.id && extra.data ? activePage.page : 1;
              const pages = Math.max(1, Math.ceil((column?.total ?? 0) / CARD_LIMIT));
              if (pages <= 1 && page === 1) return null;
              return (
                <div key={stage.id} className="flex items-center gap-1">
                  <Btn
                    size="sm"
                    variant="ghost"
                    disabled={page <= 1 || extra.loading}
                    onClick={() =>
                      setPaging(page === 2 ? null : { scope, stage: stage.id, page: page - 1 })
                    }
                  >
                    Previous {stage.title}
                  </Btn>
                  <span>
                    {formatCount(page)} / {formatCount(pages)}
                  </span>
                  <Btn
                    size="sm"
                    variant="ghost"
                    disabled={page >= pages || extra.loading}
                    onClick={() => setPaging({ scope, stage: stage.id, page: page + 1 })}
                  >
                    Next {stage.title}
                  </Btn>
                </div>
              );
            })}
          </div>
        )}
        {board.error &&
          (board.data ? (
            <LoadFailed what="the pipeline" error={board.error} onRetry={board.reload} quiet />
          ) : (
            <BoardLoadFailed
              title="Could not load the pipeline."
              error={board.error}
              onRetry={board.reload}
            />
          ))}

        {!(board.error && !board.data) && (
          <PanelBoundary what="the pipeline board" resetKeys={[kind, showClosed]}>
            <ErpBoard<ErpRecord>
              label={kind === 'quotations' ? 'Quotations by stage' : 'Sales orders by stage'}
              headingLevel={2}
              columns={columns}
              items={items}
              loading={loading}
              itemKey={(record) => String(record.id ?? '')}
              columnOf={statusOf}
              canMove={allowedMove}
              onMove={onMove}
              emptyColumn="Nothing at this stage"
              renderCard={(record) => (
                <PipelineCard
                  spec={spec}
                  record={record}
                  today={today}
                  currency={currency}
                  showDates={showDates}
                />
              )}
            />
          </PanelBoundary>
        )}
        {!loading &&
          !board.error &&
          items.length === 0 &&
          loaded.length > 0 &&
          deadline !== 'all' && (
            <NoMatches
              onClear={() => setDeadline('all')}
              clearLabel="All dates"
              title="No matching deadlines"
              hint="Try another page or show all dates."
            />
          )}
        {!loading &&
          !board.error &&
          items.length === 0 &&
          loaded.length === 0 &&
          onBoard > 0 &&
          !activePage && (
            <NoMatches
              onClear={() => setClosed('1', { push: true })}
              clearLabel="Show all stages"
              icon={<ScrollTextIcon />}
              title={`No open ${noun}s`}
              hint={`Every ${noun} on the board is in a closed stage.`}
            />
          )}
        {!loading && !board.error && onBoard === 0 && search && (
          <NoMatches
            onClear={() => setQuery('')}
            clearLabel="Clear search"
            title={`No matching ${noun}s`}
            hint="Check the number or customer name."
          />
        )}
        {!loading && !board.error && items.length === 0 && onBoard === 0 && !search && (
          <EmptyStatePresentational
            icon={ScrollTextIcon}
            title={
              kind === 'orders'
                ? 'No sales orders yet'
                : mayCompose
                  ? 'Write your first quotation'
                  : 'No quotations yet'
            }
            description={
              kind === 'orders'
                ? 'Converting an accepted quotation creates one.'
                : 'Quotations written in the ERP document editor appear here by stage.'
            }
          >
            {kind === 'orders' ? (
              <ButtonLink to={`${erpModulePath('sales', 'quotations')}?status=accepted`}>
                Accepted quotations
              </ButtonLink>
            ) : (
              mayCompose && (
                <NewButton
                  noun="document"
                  to={erpModulePath('sales', 'compose')}
                  shortcut={false}
                />
              )
            )}
          </EmptyStatePresentational>
        )}
      </ErpStack>

      <ConfirmDialog
        open={pending !== null}
        title={pending ? actionConfirmTitle(pending.action.label, noun) : ''}
        body={pending?.action.confirm ?? ''}
        confirmLabel={pending?.action.label ?? 'Continue'}
        cancelLabel={pending?.action.id === 'cancel' ? `Keep ${noun}` : undefined}
        tone={pending?.action.danger ? 'danger' : 'primary'}
        busy={busy}
        onConfirm={() => pending && void run(pending)}
        onClose={() => setPending(null)}
      />
    </ErpPage>
  );
}
