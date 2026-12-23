import { useMemo, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import {
  ArrowLeftIcon,
  CheckCircle2Icon,
  ClipboardCheckIcon,
  EyeOffIcon,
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
import { sortRowsBy } from '@erp/kit/sort';
import { Timestamp } from '@erp/components/Timestamp';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, fetchEntitiesById, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { TextLink } from '../components/links';
import { refreshStock } from '../fields';
import { loadReviewLines, varianceTotals, weightOf, type ReviewLine } from '../lib/countReview';
import { COUNT_STATUS, COUNT_TYPE_LABEL, reviewColumns } from './CountReviewParts';

const VIEWS = [
  { value: '', label: 'All lines' },
  { value: 'differences', label: 'Differences' },
] as const;
type View = (typeof VIEWS)[number]['value'];
const VIEW_VALUES: readonly View[] = VIEWS.map((v) => v.value);
const whenOf = (value: unknown) => formatDate(str(value)) || '—';
const SORT_KEYS = {
  name: (r: ReviewLine) => `${r.name} ${r.variant}`,
  expected: (r: ReviewLine) => r.expected ?? 0,
  counted: (r: ReviewLine) => r.counted,
  variance: (r: ReviewLine) => r.variance ?? 0,
  value: (r: ReviewLine) => (r.variance ?? 0) * r.cost,
};

/**
 * `/erp/inventory/counts/:id`: one recorded count, line by line (expected,
 * counted, difference, an estimate of its value at cost), with Approve
 * (`approveStockCount`, posts the differences) and Cancel. A blind count
 * shows no expected quantities to a counter who cannot approve.
 */
export default function CountReviewPage() {
  const { id = '' } = useParams<{ id: string }>();
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const [view, setView] = useScreenPref<View>('lines', 'differences', { allowed: VIEW_VALUES });
  const [confirm, setConfirm] = useState<'approve' | 'cancel' | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sort, setSort] = useState<string | undefined>(undefined);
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
  // A count routed to an approval chain is decided in the Approvals inbox:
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
  const blind = rows.length > 0 && rows.every((r) => r.variance === null);
  const differing = useMemo(() => rows.filter((r) => (r.variance ?? 0) !== 0), [rows]);
  const shown = useMemo(
    () =>
      sortRowsBy(
        [...(view === 'differences' && !blind ? differing : rows)].sort(
          (a, b) => weightOf(b) - weightOf(a),
        ),
        sort,
        SORT_KEYS,
      ),
    [view, blind, differing, rows, sort],
  );
  const shownTotals = useMemo(
    () => ({
      expected: shown.reduce((s, r) => s + (r.expected ?? 0), 0),
      counted: shown.reduce((s, r) => s + r.counted, 0),
      variance: shown.reduce((s, r) => s + (r.variance ?? 0), 0),
      value: shown.reduce((s, r) => s + (r.variance && r.cost > 0 ? r.variance * r.cost : 0), 0),
    }),
    [shown],
  );
  const { over, short, value } = useMemo(() => varianceTotals(differing), [differing]);
  const status = COUNT_STATUS[str(c?.['status'])] ?? COUNT_STATUS['draft']!;

  const act = async (kind: 'approve' | 'cancel') => {
    setBusy(true);
    setError(null);
    try {
      await callErpFunction(kind === 'approve' ? 'approveStockCount' : 'cancelStockCount', {
        stock_count_id: id,
      });
      invalidateErpResources('entity:StockCount:');
      refreshStock();
      toast.push(
        kind === 'approve' ? 'Count approved; the differences are posted' : 'Count cancelled',
        'success',
      );
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'That did not go through.');
    } finally {
      setBusy(false);
      setConfirm(null);
    }
  };

  const columns = useMemo(() => reviewColumns(currency), [currency]);

  if (count.data === null) {
    return (
      <ErpPage icon={ClipboardCheckIcon} eyebrow="Inventory" title="Count not found">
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

  const awaiting = str(c?.['status']) === 'completed';
  const cancellable = ['draft', 'in_progress', 'completed'].includes(str(c?.['status']));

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
              `counted ${whenOf(c['counted_at'])}`,
            ]
              .filter(Boolean)
              .join(' · ')
          : undefined
      }
      actions={
        <>
          {awaiting && chained && (
            <TextLink to={erpModulePath('operations', 'approvals')} size="sm">
              Waiting for its approval chain: decide it in Approvals
            </TextLink>
          )}
          {awaiting && !chained && can('stockcount:approve') && (
            <Btn
              variant="primary"
              size="sm"
              disabled={busy}
              icon={<CheckCircle2Icon className="size-3.5" />}
              onClick={() => setConfirm('approve')}
            >
              Approve and post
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
            loading={count.loading || lines.loading}
            onClick={() => {
              count.reload();
              lines.reload();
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
          <p
            ref={statusRef}
            tabIndex={-1}
            className={cn(chromeText.sm, focusRing, 'flex flex-wrap items-center gap-2 text-ink2')}
          >
            <Chip tone={status.tone} icon={null}>
              {status.label}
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
            <StatTile label="Lines counted" value={formatCount(rows.length)} />
            <StatTile
              label="Differences"
              value={blind ? '—' : formatCount(differing.length)}
              hint={blind ? 'Hidden: a blind count' : 'Lines that move stock'}
              tone={differing.length > 0 ? 'warn' : 'good'}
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
              tone={value < 0 ? 'bad' : 'neutral'}
            />
          </KpiRow>
        )}
        {blind && (
          <p className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink3')}>
            <EyeOffIcon aria-hidden="true" className="size-3.5" />
            Blind counts hide what the books expect from whoever cannot approve counts.
          </p>
        )}
        {lines.data && !blind && (
          <ErpToolbar
            label="Count lines view"
            sticky
            start={<Segments label="Show" options={VIEWS} value={view} onChange={setView} />}
          />
        )}
        {!(lines.error && !lines.data) && (
          <ErpSection
            title="Lines"
            landmark
            resetKeys={[view]}
            count={lines.data ? shown.length : undefined}
            description={blind ? undefined : 'Largest differences at cost first'}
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
                        {view === 'differences' && !blind ? 'Differences' : 'All lines'}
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
                  view === 'differences'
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
        open={confirm === 'approve'}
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
        open={confirm === 'cancel'}
        title="Cancel this count?"
        body="The count is closed without changing any stock."
        confirmLabel="Cancel count"
        cancelLabel="Keep count"
        busy={busy}
        restoreFocusTo={statusRef}
        onConfirm={() => void act('cancel')}
        onClose={() => setConfirm(null)}
      />
    </ErpPage>
  );
}
