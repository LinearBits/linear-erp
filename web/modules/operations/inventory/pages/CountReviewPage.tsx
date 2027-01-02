import { useMemo, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import {
  ArrowLeftIcon,
  CheckCircle2Icon,
  ClipboardCheckIcon,
  EyeOffIcon,
  ListChecksIcon,
  Undo2Icon,
  XCircleIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import {
  countOf,
  formatCount,
  formatDate,
  formatDateTime,
  formatMoney,
  formatQuantity,
} from '@erp/kit/format';
import { Timestamp } from '@erp/components/Timestamp';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { StatTile } from '@erp/components/charts/StatParts';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField, noMatchesEmpty } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { TextLink } from '../components/links';
import { refreshStock } from '../lib/fields';
import {
  hasDifference,
  loadReviewLines,
  varianceTotals,
  reviewRows,
  VIEWS,
  type View,
} from '../lib/countReview';
import { COUNT_STATUS, COUNT_TYPE_LABEL, reviewColumns } from './CountReviewParts';

const VIEW_VALUES: readonly View[] = VIEWS.map((v) => v.value);
const BLIND_VIEWS = VIEWS.filter((v) => v.value === '' || v.value === 'uncounted');
type Step = 'approve' | 'cancel' | 'reopen';
const STEPS: Readonly<Record<Step, { readonly fn: string; readonly done: string }>> = {
  approve: { fn: 'approveStockCount', done: 'Count approved; the differences are posted' },
  cancel: { fn: 'cancelStockCount', done: 'Count cancelled' },
  reopen: { fn: 'reopenStockCount', done: 'The count can be counted on' },
};
const whenOf = (value: unknown) => formatDate(str(value)) || '—';

/**
 * `/erp/inventory/counts/:id`: one recorded count, line by line (expected,
 * counted, difference, an estimate of its value at cost), with Approve
 * (`approveStockCount`, posts the differences), Send back to counting
 * (`reopenStockCount`) and Cancel. A blind count
 * shows no expected quantities to a counter who cannot approve.
 */
export default function CountReviewPage() {
  const { id = '' } = useParams<{ id: string }>();
  return <CountReview key={id} id={id} />;
}

function CountReview({ id }: { readonly id: string }) {
  const toast = useToast();
  const navigate = useNavigate();
  const sheetPath = erpModulePath('inventory', `count/${id}`);
  const can = useErpCan();
  const currency = useErpCurrency();
  const [view, setView] = useScreenPref<View>('lines', 'differences', { allowed: VIEW_VALUES });
  const [confirm, setConfirm] = useState<Step | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sort, setSort] = useState<string | undefined>(undefined);
  const [query, setQuery] = useState('');
  const statusRef = useRef<HTMLParagraphElement>(null);

  const count = useErpResource(id ? `entity:StockCount:review:${id}` : null, async (signal) => {
    const page = await listEntities('StockCount', {
      size: 1,
      filter: { id },
      fields: [
        'id',
        'count_number',
        'warehouse_id',
        'count_type',
        'status',
        'counted_at',
        'counted_by',
        'created_at',
        'approved_at',
        'approved_by',
        'notes',
      ],
      signal,
    });
    return page.items[0] ?? null;
  });
  const lines = useErpResource(id ? `entity:StockCount:review-lines:${id}` : null, (signal) =>
    loadReviewLines(id, signal),
  );
  // A count with an approval request is decided in the Approvals inbox:
  // approving it here is refused.
  const chain = useErpResource(
    id ? `entity:ApprovalWorkflow:stock-count:${id}` : null,
    async (signal) => {
      const page = await listEntities('ApprovalWorkflow', {
        size: 1,
        filter: { entity_type: 'stock_count', entity_id: id, status: 'pending' },
        fields: ['id'],
        signal,
      });
      return page.items.length > 0;
    },
  );
  const chained = chain.data === true;
  const c = count.data;
  const warehouseId = str(c?.['warehouse_id']);
  const warehouse = useErpResource(
    warehouseId ? `entity:Warehouse:labels:${warehouseId}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById(
        'Warehouse',
        [warehouseId],
        signal,
        labelFields('Warehouse'),
      );
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );

  const rows = useMemo(() => lines.data ?? [], [lines.data]);
  const counted = useMemo(() => rows.filter((r) => r.counted !== null), [rows]);
  const status = str(c?.['status']);
  const counting = status === 'in_progress';
  // Until the count is finished its lines are not compared with the books.
  const blind =
    (status !== 'completed' && status !== 'approved') ||
    (rows.length > 0 && rows.every((row) => row.expected === null && row.variance === null));
  const activeView = blind && view !== 'uncounted' ? '' : view;
  const differing = useMemo(() => rows.filter(hasDifference), [rows]);
  const clearFilters = () => {
    setView('');
    setQuery('');
  };
  const shown = useMemo(
    () => reviewRows(rows, activeView, query, sort, blind),
    [activeView, blind, rows, sort, query],
  );
  const shownTotals = useMemo(
    () => ({
      expected: shown.reduce((s, r) => s + (r.expected ?? 0), 0),
      counted: shown.reduce((s, r) => s + (r.counted ?? 0), 0),
      variance: shown.reduce((s, r) => s + (r.variance ?? 0), 0),
      value: shown.reduce((s, r) => s + (r.variance && r.cost > 0 ? r.variance * r.cost : 0), 0),
    }),
    [shown],
  );
  const { over, short, value } = useMemo(() => varianceTotals(differing), [differing]);
  const statusChip = COUNT_STATUS[status] ?? COUNT_STATUS['draft']!;

  const act = async (step: Step) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      const result = await callErpFunction<{
        readonly status?: string;
        readonly approval_note?: string;
      }>(STEPS[step].fn, { stock_count_id: id });
      invalidateErpResources('entity:StockCount:');
      if (result?.status === 'pending_approval') {
        invalidateErpResources('entity:ApprovalWorkflow:');
        invalidateErpResources('operations:inbox');
        invalidateErpResources('operations:hub');
        toast.push(`Sent for approval. ${result.approval_note ?? ''}`.trim(), 'info');
        return;
      }
      if (step === 'approve') refreshStock();
      toast.push(STEPS[step].done, 'success');
      if (step === 'reopen' && can('stockcount:create')) void navigate(sheetPath);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'That did not go through.');
    } finally {
      setBusy(false);
      setConfirm(null);
    }
  };

  const columns = useMemo(
    () =>
      reviewColumns(currency).map((column) =>
        blind && column.key !== 'name' && column.key !== 'counted'
          ? { ...column, sortable: false }
          : column,
      ),
    [currency, blind],
  );

  if (count.data === null) {
    return (
      <ErpPage size="large" icon={ClipboardCheckIcon} eyebrow="Inventory" title="Count not found">
        <EmptyState
          title="This count was not found"
          hint="It may belong to another company."
          action={
            <TextLink to={erpModulePath('inventory', 'counts')} size="sm">
              All stock counts
            </TextLink>
          }
        />
      </ErpPage>
    );
  }

  const awaiting = status === 'completed';
  const mayApprove =
    awaiting &&
    chain.data === false &&
    !chain.loading &&
    !chain.error &&
    can('stockcount:approve') &&
    !blind &&
    !lines.loading &&
    !lines.error &&
    Boolean(lines.data);
  const cancellable = ['draft', 'in_progress', 'completed'].includes(status);

  return (
    <ErpPage
      icon={ClipboardCheckIcon}
      eyebrow="Inventory · Stock count"
      title={c ? str(c['count_number']) || 'Stock count' : 'Stock count'}
      description={
        c
          ? [
              warehouse.data?.get(warehouseId),
              COUNT_TYPE_LABEL[str(c['count_type'])],
              counting
                ? `started ${whenOf(c['created_at'])}`
                : `counted ${whenOf(c['counted_at'])}`,
            ]
              .filter(Boolean)
              .join(' · ')
          : undefined
      }
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'inventory.adjustment_policy',
              title: 'Stock adjustment policy',
            }}
          >
            Adjustment policy flow
          </LogicFlowButton>
          {awaiting && chained && (
            <TextLink to={erpModulePath('operations', 'approvals')} size="sm">
              Waiting for approval: decide it in Approvals
            </TextLink>
          )}
          {awaiting && !chained && can('stockcount:approve') && (
            <Btn
              variant="primary"
              size="sm"
              disabled={busy || !mayApprove}
              icon={<CheckCircle2Icon className="size-3.5" />}
              onClick={() => setConfirm('approve')}
            >
              Approve and post
            </Btn>
          )}
          {counting && can('stockcount:create') && (
            <ButtonLink
              to={sheetPath}
              variant="primary"
              icon={<ListChecksIcon className="size-3.5" />}
            >
              Continue counting
            </ButtonLink>
          )}
          {awaiting && can('stockcount:edit') && (
            <Btn
              variant="ghost"
              size="sm"
              disabled={busy}
              icon={<Undo2Icon className="size-3.5" />}
              onClick={() => setConfirm('reopen')}
            >
              Send back to counting
            </Btn>
          )}
          {cancellable && can('stockcount:edit') && (
            <Btn
              variant="danger"
              size="sm"
              disabled={busy}
              icon={<XCircleIcon className="size-3.5" />}
              onClick={() => setConfirm('cancel')}
            >
              Cancel count
            </Btn>
          )}
          <RefreshButton
            loading={count.loading || lines.loading || chain.loading}
            onClick={() => {
              count.reload();
              lines.reload();
              chain.reload();
            }}
            updatedAt={[count.updatedAt, lines.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <Link
          to={erpModulePath('inventory', 'counts')}
          className={cn(
            chromeText.xs,
            focusRing,
            'inline-flex w-fit items-center gap-1 text-ink3 hover:text-ink',
          )}
        >
          <ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
          Stock counts
        </Link>
        {error && <ErpFormError>{error}</ErpFormError>}
        {awaiting && chain.error && can('stockcount:approve') && (
          <InlineLoadFailed
            quiet
            what="the approval status"
            error={chain.error}
            onRetry={chain.reload}
          />
        )}
        {count.error &&
          (count.data ? (
            <InlineLoadFailed
              quiet
              what="the count"
              error={count.error}
              onRetry={count.reload}
              retryLabel="Retry"
            />
          ) : (
            <LoadFailed
              title="Could not load the count"
              error={count.error}
              onRetry={count.reload}
            />
          ))}
        {c && (
          <RecordAutomationBar
            entity="StockCount"
            recordId={id}
            recordLabel={str(c['count_number'])}
            record={c}
          />
        )}
        {c && (
          <p
            ref={statusRef}
            tabIndex={-1}
            className={cn(chromeText.sm, focusRing, 'flex flex-wrap items-center gap-2 text-ink2')}
          >
            <Chip tone={statusChip.tone} icon={null}>
              {statusChip.label}
            </Chip>
            {formatDateTime(str(c['approved_at'])) && (
              <span>
                Approved <Timestamp value={str(c['approved_at'])} />
              </span>
            )}
            {str(c['notes']) && <span className="text-ink3">{str(c['notes'])}</span>}
          </p>
        )}
        {lines.error && lines.data && (
          <InlineLoadFailed
            quiet
            what="the lines"
            error={lines.error}
            onRetry={lines.reload}
            retryLabel="Retry"
          />
        )}
        {lines.error && !lines.data ? (
          <LoadFailed title="Could not load the lines" error={lines.error} onRetry={lines.reload} />
        ) : !lines.data ? (
          <KpiStripSkeleton />
        ) : (
          <KpiRow label="Count result" busy={lines.loading}>
            <StatTile
              label="Lines counted"
              value={formatCount(counted.length)}
              hint={
                counted.length < rows.length
                  ? counting
                    ? `of ${formatCount(rows.length)}`
                    : `${countOf(rows.length - counted.length, 'line')} not counted; their stock stays`
                  : undefined
              }
            />
            <StatTile
              label="Differences"
              value={blind ? '—' : formatCount(differing.length)}
              hint={
                counting
                  ? 'Worked out when the count is finished'
                  : blind
                    ? 'Hidden: a blind count'
                    : 'Lines that move stock'
              }
              tone={blind ? 'neutral' : differing.length > 0 ? 'warn' : 'good'}
            />
            <StatTile
              label="Found more / missing"
              value={blind ? '—' : `+${formatQuantity(over)} / −${formatQuantity(short)}`}
              hint="Units"
            />
            <StatTile
              label="Value at cost"
              value={blind ? '—' : formatMoney(value, currency)}
              hint="Estimate from cost prices; approval posts at average cost"
              tone={!blind && value < 0 ? 'bad' : 'neutral'}
            />
          </KpiRow>
        )}
        {blind && !counting && (
          <p className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink3')}>
            <EyeOffIcon aria-hidden="true" className="size-3.5" />
            Blind counts hide what the books expect from whoever cannot approve counts.
          </p>
        )}
        {lines.data && (
          <ErpToolbar
            label="Count lines view"
            sticky
            start={
              <>
                <Segments
                  label="Show"
                  options={blind ? BLIND_VIEWS : VIEWS}
                  value={activeView}
                  onChange={setView}
                />
                <SearchField
                  label="Search count lines"
                  placeholder={blind ? 'Item, variant or SKU' : 'Item, SKU, serial or batch'}
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  slashFocus
                  className="w-56 max-w-full"
                />
              </>
            }
            end={
              <span role="status" className={cn(chromeText.xs, 'text-ink2')}>
                {formatCount(shown.length)} of {formatCount(rows.length)} lines
              </span>
            }
          />
        )}
        {!(lines.error && !lines.data) && (
          <ErpSection
            title="Lines"
            landmark
            resetKeys={[activeView]}
            count={lines.data ? shown.length : undefined}
            description={blind || sort ? undefined : 'Largest differences at cost first'}
          >
            {!lines.data ? (
              <div className="p-[var(--erp-panel-pad,0.75rem)]">
                <Skeleton className="h-40" />
              </div>
            ) : (
              <DataTable
                label="Count lines"
                columns={columns}
                rows={shown}
                rowKey={(r) => r.id}
                sort={sort}
                onSort={setSort}
                footer={
                  shown.length > 1 ? (
                    <tr className="border-t border-edge bg-panel2">
                      <th
                        scope="row"
                        className={cn(chromeText.xs, 'text-start font-medium text-ink3')}
                      >
                        {query.trim()
                          ? 'Matching lines'
                          : VIEWS.find((option) => option.value === activeView)?.label}
                      </th>
                      <td className="erp-num text-ink2">
                        {blind ? '—' : formatQuantity(shownTotals.expected)}
                      </td>
                      <td className="erp-num text-ink2">{formatQuantity(shownTotals.counted)}</td>
                      <td className="erp-num font-semibold text-ink">
                        {blind
                          ? '—'
                          : `${shownTotals.variance < 0 ? '−' : shownTotals.variance > 0 ? '+' : ''}${formatQuantity(Math.abs(shownTotals.variance))}`}
                      </td>
                      <td className="erp-num font-semibold text-ink">
                        {blind ? '—' : formatMoney(shownTotals.value, currency)}
                      </td>
                    </tr>
                  ) : undefined
                }
                empty={
                  query.trim() || (activeView && activeView !== 'differences')
                    ? noMatchesEmpty({
                        query,
                        onClear: clearFilters,
                        title: 'No matching count lines',
                      })
                    : activeView === 'differences'
                      ? {
                          title: 'Every line matches the books',
                          hint: 'Approving it changes no stock.',
                          ...(rows.length > 0
                            ? {
                                action: (
                                  <Btn variant="quiet" onClick={() => setView('')}>
                                    Show all lines
                                  </Btn>
                                ),
                              }
                            : {}),
                        }
                      : { title: 'No lines' }
                }
              />
            )}
          </ErpSection>
        )}
      </ErpStack>
      <ConfirmDialog
        open={confirm === 'approve' && mayApprove}
        title="Approve this count?"
        body={`The counted quantities replace the stock on hand: ${countOf(differing.length, 'line')} ${differing.length === 1 ? 'changes' : 'change'}. A difference above your adjustment limit is refused; a manager approves it then.`}
        confirmLabel="Approve and post"
        tone="primary"
        busy={busy}
        restoreFocusTo={statusRef}
        onConfirm={() => void act('approve')}
        onClose={() => setConfirm(null)}
      />
      <ConfirmDialog
        open={confirm === 'reopen'}
        title="Send this count back to counting?"
        body="What was counted stays on the sheet and can be corrected. The count has to be finished again before it can be approved."
        confirmLabel="Send back"
        tone="primary"
        busy={busy}
        restoreFocusTo={statusRef}
        onConfirm={() => void act('reopen')}
        onClose={() => {
          if (!busy) setConfirm(null);
        }}
      />
      <ConfirmDialog
        open={confirm === 'cancel'}
        title="Cancel this count?"
        body="The count is closed without changing any stock."
        confirmLabel="Cancel count"
        cancelLabel="Keep count"
        busy={busy}
        restoreFocusTo={statusRef}
        onConfirm={() => void act('cancel')}
        onClose={() => {
          if (!busy) setConfirm(null);
        }}
      />
    </ErpPage>
  );
}
