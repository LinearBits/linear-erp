import { useMemo, useState } from 'react';
import { KanbanSquareIcon, ScrollTextIcon, Table2Icon } from 'lucide-react';
import { EmptyStatePresentational, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { formatCount, formatList, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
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
import { LoadFailed as BoardLoadFailed, NoMatches } from '@erp/components/HubParts';
import { KpiStrip, KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import {
  invoicedRate,
  moveAction,
  parseDocumentMetrics,
  PIPELINE_KINDS,
  PIPELINES,
  statusOf,
  sumAmounts,
  visibleStages,
  winRate,
  type PipelineKind,
} from '../lib/pipeline';
import { actionDoneText } from '@erp/components/entityActions';
import { errorText, percent } from '../lib/format';
import { PipelineCard } from '../components/PipelineCard';
import { actionConfirmTitle } from '@erp/kit/actionRules';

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
  const spec = PIPELINES[kind];
  const noun = kind === 'quotations' ? 'quotation' : 'sales order';
  const today = localIsoDay();
  const [pending, setPending] = useState<PendingMove | null>(null);
  const [busy, setBusy] = useState(false);
  const [showDates, setShowDates] = useScreenPref<boolean>('cardDates', true);
  const money = (value: number) => formatMoney(value, currency);

  const metrics = useErpResource(`sales:pipeline:${kind}:metrics`, async (signal) =>
    parseDocumentMetrics(await callErpFunction<unknown>(spec.metricsFunction, {}, signal)),
  );
  // Every stage loads (closed ones too) so the win rate counts lost quotations.
  const board = useErpResource(`entity:${spec.entity}:pipeline`, async (signal) => {
    const pages = await Promise.all(
      spec.stages.map((stage) =>
        listEntities(spec.entity, {
          filter: { status: stage.id },
          sort: spec.sort,
          size: CARD_LIMIT,
          fields: spec.fields,
          signal,
        }),
      ),
    );
    return spec.stages.map((stage, i): StageCards => ({
      stage: stage.id,
      items: pages[i]?.items ?? [],
      total: pages[i]?.total ?? 0,
    }));
  });

  const byStage = useMemo(
    () => new Map((board.data ?? []).map((column) => [column.stage, column])),
    [board.data],
  );
  const counts = useMemo(
    () => Object.fromEntries((board.data ?? []).map((column) => [column.stage, column.total])),
    [board.data],
  );
  const stagesShown = useMemo(() => visibleStages(spec, showClosed), [spec, showClosed]);
  const items = useMemo(
    () => stagesShown.flatMap((stage) => byStage.get(stage.id)?.items ?? []),
    [stagesShown, byStage],
  );
  const columns: ErpBoardColumn[] = stagesShown.map((stage) => {
    const column = byStage.get(stage.id);
    const shown = column?.items.length ?? 0;
    const total = column?.total ?? 0;
    return {
      id: stage.id,
      title: stage.title,
      tone: stage.tone,
      meta: column
        ? `${money(sumAmounts(column.items))}${total > shown ? ` · ${formatCount(shown)} of ${formatCount(total)}` : ''}`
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
    if (!action || busy) return;
    if (action.confirm) setPending({ record, action });
    else void run({ record, action });
  };

  const m = metrics.data;
  const lost = (counts['rejected'] ?? 0) + (counts['expired'] ?? 0) + (counts['cancelled'] ?? 0);
  const currencies =
    m && m.currencies.length > 1 ? `Across ${formatList(m.currencies)}` : undefined;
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
            loading={board.loading || metrics.loading}
            onClick={() => {
              board.reload();
              metrics.reload();
            }}
            updatedAt={[board.updatedAt, metrics.updatedAt]}
          />
          {mayCompose && <NewButton noun="document" to={erpModulePath('sales', 'compose')} />}
        </>
      }
    >
      <ErpStack>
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
              label="Win rate"
              value={percent(winRate(counts))}
              hint="Of quotations decided"
            />
            <StatTile
              label="Pipeline value"
              value={money(m.amount)}
              hint={currencies ?? 'Excludes lost and cancelled'}
            />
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
              label="Invoiced"
              value={percent(invoicedRate(counts))}
              hint="Of orders not cancelled"
              tone="good"
            />
            <StatTile
              label="Order value"
              value={money(m.amount)}
              hint={currencies ?? 'Excludes cancelled'}
            />
          </KpiStrip>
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
                  money={money}
                  showDates={showDates}
                />
              )}
            />
          </PanelBoundary>
        )}
        {!loading && !board.error && items.length === 0 && onBoard > 0 && (
          <NoMatches
            onClear={() => setClosed('1', { push: true })}
            clearLabel="Show all stages"
            icon={<ScrollTextIcon />}
            title={`No open ${noun}s`}
            hint={`Every ${noun} on the board is in a closed stage.`}
          />
        )}
        {!loading && !board.error && items.length === 0 && onBoard === 0 && (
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
