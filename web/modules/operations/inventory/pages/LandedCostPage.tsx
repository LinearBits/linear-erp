import { useMemo, useState } from 'react';
import { PlusIcon, ReceiptIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyStatePresentational, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatList, formatMoney, showingOf } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { num, str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Sheet } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { TextLink } from '../components/links';
import {
  costTypeLabel,
  methodLabel,
  readLandedCostDetail,
  type LandedCostDetail,
} from '../lib/landedCost';
import { loadLandedReceipts } from '../lib/landedCostReads';
import { AllocationDetail } from './LandedCostDetail';
import { ReversedNotice, ReverseLandedCostForm } from './LandedCostReverse';
import { AllocateSheet, dateOf } from './LandedCostSheets';

const SAMPLE = 200;

interface AllocationRow {
  readonly id: string;
  readonly receiptId: string;
  readonly total: number;
  readonly createdAt: string;
  readonly reference: string;
  readonly reversed: boolean;
  readonly reversedAt: string;
  readonly reversalReason: string;
  readonly detail: LandedCostDetail;
}

/**
 * `/erp/inventory/landed-costs`: freight, duty and other costs of a received
 * delivery spread over its lines and capitalised into the items' cost
 * (inventory `allocateLandedCosts`), one per bill, and taken back when wrong
 * (`reverseLandedCost`).
 */
export default function LandedCostPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [preselect, setPreselect] = useQueryParam('receipt', '');
  const [allocating, setAllocating] = useState(preselect !== '');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [reversing, setReversing] = useState(false);
  const [reverseReason, setReverseReason] = useState('');
  const [reverseBusy, setReverseBusy] = useState(false);
  const select = (row: AllocationRow | null) => {
    setSelectedId(row?.id ?? null);
    setReversing(false);
    setReverseReason('');
  };
  const [sort, setSort] = useState<string | undefined>(undefined);
  const canAllocate = can('landedcost:create');

  const costs = useErpResource('entity:LandedCost:page', (signal) =>
    listEntities('LandedCost', {
      size: SAMPLE,
      sort: '-created_at',
      fields: [
        'id',
        'goods_receipt_id',
        'total_cost',
        'status',
        'bill_reference',
        'reversed_at',
        'reversal_reason',
        'raw_payload',
        'created_at',
      ],
      signal,
    }),
  );
  const receipts = useErpResource('entity:GoodsReceipt:landed', loadLandedReceipts);

  const rows: AllocationRow[] = useMemo(
    () =>
      (costs.data?.items ?? []).map((r) => ({
        id: String(r.id),
        receiptId: str(r['goods_receipt_id']),
        total: num(r['total_cost']),
        createdAt: str(r['created_at']),
        reference: str(r['bill_reference']),
        reversed: str(r['status']) === 'reversed',
        reversedAt: str(r['reversed_at']),
        reversalReason: str(r['reversal_reason']),
        detail: readLandedCostDetail(r['raw_payload']),
      })),
    [costs.data],
  );
  const receiptById = useMemo(
    () => new Map((receipts.data?.items ?? []).map((r) => [String(r.id), r])),
    [receipts.data],
  );
  const selected = rows.find((r) => r.id === selectedId) ?? null;
  const received = receipts.data?.items ?? [];
  const open = useMemo(
    () => (receipts.data?.items ?? []).filter((r) => !receipts.data?.costs.has(String(r.id))),
    [receipts.data],
  );
  const landed = useMemo(() => rows.filter((r) => !r.reversed), [rows]);
  const totalLanded = useMemo(() => landed.reduce((s, r) => s + r.total, 0), [landed]);
  const sampled = (costs.data?.total ?? 0) > rows.length;
  const receiptField = (row: AllocationRow, field: string) =>
    str(receiptById.get(row.receiptId)?.[field]);
  const sortedRows = useMemo(
    () =>
      sortRowsBy(rows, sort, {
        receipt: (r) => str(receiptById.get(r.receiptId)?.['receipt_number']),
        supplier: (r) => str(receiptById.get(r.receiptId)?.['supplier_name']),
        method: (r) => methodLabel(r.detail.method),
        date: (r) => r.createdAt,
        total: (r) => r.total,
      }),
    [rows, sort, receiptById],
  );
  const { activeKey } = useListCursor(sortedRows, (r) => r.id, { onOpen: select });

  const closeAllocate = () => {
    setAllocating(false);
    if (preselect) setPreselect(null);
  };

  const columns: DataTableColumn<AllocationRow>[] = [
    {
      key: 'receipt',
      header: 'Receipt',
      sortable: true,
      render: (r) => (
        <span className="font-medium text-ink">
          {receiptField(r, 'receipt_number') || 'Goods receipt'}
        </span>
      ),
    },
    {
      key: 'supplier',
      header: 'Supplier',
      sortable: true,
      render: (r) => receiptField(r, 'supplier_name') || '—',
    },
    {
      key: 'costs',
      header: 'Costs',
      render: (r) => (
        <span className="flex flex-wrap items-center gap-1.5">
          {r.detail.costs.length
            ? formatList([...new Set(r.detail.costs.map((c) => costTypeLabel(c.type)))])
            : '—'}
          {r.reference && <span className="text-ink3">{r.reference}</span>}
          {r.reversed && (
            <Chip tone="warn" icon={null}>
              Reversed
            </Chip>
          )}
        </span>
      ),
    },
    {
      key: 'method',
      header: 'Spread',
      sortable: true,
      render: (r) => methodLabel(r.detail.method),
    },
    {
      key: 'date',
      header: 'Allocated',
      sortable: true,
      render: (r) =>
        dateOf(r.createdAt) === '—' ? '—' : <Timestamp value={r.createdAt} show="date" />,
    },
    {
      key: 'total',
      header: 'Total',
      align: 'right',
      sortable: true,
      render: (r) => (
        <span
          className={cn('erp-num font-medium', r.reversed ? 'text-ink3 line-through' : 'text-ink')}
        >
          {money(r.total)}
        </span>
      ),
    },
  ];

  const loading = costs.loading || receipts.loading;
  const costsFailed = Boolean(costs.error) && !costs.data;
  const failed = costsFailed || (Boolean(receipts.error) && !receipts.data);
  const staleError = failed ? null : (costs.error ?? receipts.error);
  const firstVisit = costs.data?.total === 0 && Boolean(receipts.data);

  return (
    <ErpPage
      size="large"
      icon={ReceiptIcon}
      eyebrow="Inventory"
      title="Landed costs"
      description="Spread freight, duty, insurance and handling over a received delivery: they raise the items’ average cost."
      actions={
        <>
          <RefreshButton
            loading={loading}
            onClick={() => {
              costs.reload();
              receipts.reload();
            }}
            updatedAt={[costs.updatedAt, receipts.updatedAt]}
          />
          {canAllocate && (
            <NewButton
              label="Allocate costs"
              disabled={received.length === 0}
              onClick={() => setAllocating(true)}
            />
          )}
        </>
      }
    >
      <ErpStack>
        {staleError && (
          <InlineLoadFailed
            quiet
            what="landed costs"
            error={staleError}
            onRetry={() => {
              costs.reload();
              receipts.reload();
            }}
            retryLabel="Retry"
          />
        )}
        {failed ? (
          <LoadFailed
            title="Could not load landed costs"
            error={costsFailed ? costs.error : receipts.error}
            onRetry={() => {
              costs.reload();
              receipts.reload();
            }}
          />
        ) : !costs.data ? (
          <KpiStripSkeleton count={3} />
        ) : (
          <KpiRow label="Landed costs" busy={loading}>
            <StatTile
              label="Allocations"
              value={formatCount(costs.data.total ?? rows.length)}
              hint={`On ${countOf(new Set(landed.map((r) => r.receiptId)).size, 'receipt')}`}
            />
            <StatTile
              label="Total landed"
              value={money(totalLanded)}
              hint={sampled ? `Latest ${formatCount(rows.length)}` : 'Capitalised into cost'}
            />
            <StatTile
              label="Receipts without costs"
              value={formatCount(open.length)}
              hint={
                (receipts.data?.total ?? 0) > (receipts.data?.items.length ?? 0)
                  ? `Of the latest ${formatCount(receipts.data?.items.length ?? 0)} received`
                  : 'Received, none allocated'
              }
              tone={open.length > 0 ? 'warn' : 'neutral'}
            />
          </KpiRow>
        )}

        {canAllocate && open.length > 0 && (
          <ErpSection
            title="Waiting for their costs"
            count={open.length}
            description={open.length > 8 ? 'The latest 8 received deliveries' : undefined}
            padded
          >
            <ul
              className="flex flex-wrap gap-1.5"
              aria-label="Received deliveries without landed costs"
            >
              {open.slice(0, 8).map((r) => (
                <li key={String(r.id)}>
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() => {
                      setPreselect(String(r.id));
                      setAllocating(true);
                    }}
                    className={cn(
                      chromeText.xs,
                      focusRing,
                      'erp-card inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-ink2 hover:text-ink',
                    )}
                  >
                    <span className="font-medium text-ink">
                      {str(r['receipt_number']) || 'Receipt'}
                    </span>
                    {str(r['supplier_name']) && <span>{str(r['supplier_name'])}</span>}
                    <PlusIcon
                      aria-hidden="true"
                      className="size-3 text-[var(--eh,var(--accent))]"
                    />
                  </button>
                </li>
              ))}
            </ul>
          </ErpSection>
        )}

        {!costsFailed && (
          <ErpSection
            title="Allocations"
            count={costs.data ? rows.length : undefined}
            description={
              sampled ? showingOf(rows.length, costs.data?.total ?? 0, 'allocation') : undefined
            }
            landmark
          >
            {firstVisit ? (
              <div className="p-[var(--erp-panel-pad,0.75rem)]">
                <EmptyStatePresentational
                  icon={ReceiptIcon}
                  title={
                    !canAllocate
                      ? 'No landed costs yet'
                      : open.length > 0
                        ? 'Allocate your first landed cost'
                        : 'Receive a delivery to add its costs'
                  }
                  description={
                    canAllocate
                      ? 'Freight, duty and other import costs of a received delivery go into its items’ cost here.'
                      : 'Freight, duty and other import costs show here once someone allocates them to a received delivery.'
                  }
                >
                  {canAllocate && open.length > 0 ? (
                    <NewButton
                      label="Allocate costs"
                      shortcut={false}
                      onClick={() => setAllocating(true)}
                    />
                  ) : open.length === 0 && can('goodsreceipt:view') ? (
                    <TextLink to={erpModulePath('inventory', 'receipts')} size="sm">
                      Goods receipts
                    </TextLink>
                  ) : null}
                </EmptyStatePresentational>
              </div>
            ) : (
              <DataTable
                label="Landed cost allocations"
                columns={columns}
                rows={sortedRows}
                rowKey={(r) => r.id}
                loading={!costs.data || (rows.length === 0 && !receipts.data && !receipts.error)}
                sort={sort}
                onSort={setSort}
                onRowActivate={select}
                activeKey={activeKey}
                footer={
                  rows.length > 1 ? (
                    <tr className="border-t border-edge bg-panel2">
                      <th
                        scope="row"
                        colSpan={5}
                        className={cn(chromeText.xs, 'text-start font-medium text-ink3')}
                      >
                        {sampled ? 'Total shown' : 'Total landed'}
                      </th>
                      <td className="erp-num font-semibold text-ink">{money(totalLanded)}</td>
                    </tr>
                  ) : undefined
                }
                empty={{
                  icon: <ReceiptIcon />,
                  title: 'No landed costs yet',
                  hint: 'The received deliveries could not load, so their costs cannot be added now.',
                }}
              />
            )}
          </ErpSection>
        )}
      </ErpStack>

      {allocating && receipts.data && (
        <AllocateSheet
          key={preselect || 'new'}
          open
          onClose={closeAllocate}
          receipts={received}
          costs={receipts.data.costs}
          initialReceipt={preselect}
          currency={currency}
        />
      )}

      <Sheet
        open={selected !== null}
        onClose={() => select(null)}
        dirty={reverseReason.trim() !== ''}
        busy={reverseBusy}
        title={str(receiptById.get(selected?.receiptId ?? '')?.['receipt_number']) || 'Landed cost'}
        subtitle={
          selected
            ? `${methodLabel(selected.detail.method)} · ${dateOf(selected.createdAt)}`
            : undefined
        }
        footer={
          selected && !reversing ? (
            <>
              {can('landedcost:void') && !selected.reversed && (
                <Btn variant="quiet" onClick={() => setReversing(true)}>
                  Reverse
                </Btn>
              )}
              {canAllocate && receiptById.has(selected.receiptId) && (
                <Btn
                  variant="primary"
                  onClick={() => {
                    setPreselect(selected.receiptId);
                    setAllocating(true);
                    select(null);
                  }}
                >
                  Add another cost
                </Btn>
              )}
            </>
          ) : undefined
        }
      >
        {selected && (
          <PanelBoundary what="this allocation" resetKeys={[selected.id]} bare>
            <AllocationDetail
              detail={selected.detail}
              total={selected.total}
              reference={selected.reference}
              money={money}
              notice={
                selected.reversed ? (
                  <ReversedNotice at={selected.reversedAt} reason={selected.reversalReason} />
                ) : reversing ? (
                  <ReverseLandedCostForm
                    key={selected.id}
                    id={selected.id}
                    reason={reverseReason}
                    onReason={setReverseReason}
                    onBusy={setReverseBusy}
                    money={money}
                    onClose={() => {
                      setReversing(false);
                      setReverseReason('');
                    }}
                  />
                ) : undefined
              }
            />
          </PanelBoundary>
        )}
      </Sheet>
    </ErpPage>
  );
}
