import { useMemo, useState } from 'react';
import {
  CalendarClockIcon,
  PackageCheckIcon,
  PackagePlusIcon,
  ShoppingCartIcon,
  TruckIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { addDays, dayLongLabel, localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { callErpFunction, createEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { budgetingPath } from '../lib/presentation';
import {
  coverLabel,
  defaultPicked,
  draftGroups,
  itemWarnings,
  needsAction,
  needsOrder,
  planTotals,
  URGENCY,
  type ProjectionRow,
  type ReplenishmentItem,
  type ReplenishmentPlan,
} from '../lib/replenishment';

const SERVICE_LEVELS = ['90', '95', '98', '99'] as const;
type ServiceLevel = (typeof SERVICE_LEVELS)[number];
const CYCLES = ['14', '30', '60', '90'] as const;
type Cycle = (typeof CYCLES)[number];

const REF_FIELDS: readonly ErpEntityField[] = [
  { key: 'supplier_id', label: 'Supplier', type: 'ref', refEntity: 'Vendor' },
  { key: 'warehouse_id', label: 'Warehouse', type: 'ref', refEntity: 'Warehouse' },
];

const PLAN_KEY = 'entity:ForecastModel:replenishment';
const dash = <span className="text-ink3">—</span>;
const itemKey = (item: ReplenishmentItem) => item.model_id;
const projectionKey = (row: ProjectionRow) => row.period_start;

const PROJECTION_COLUMNS: readonly DataTableColumn<ProjectionRow>[] = [
  { key: 'label', header: 'Period', render: (r) => <span className="text-ink">{r.label}</span> },
  {
    key: 'opening',
    header: 'Opens with',
    align: 'right',
    render: (r) => <span className="erp-num">{formatQuantity(r.opening)}</span>,
  },
  {
    key: 'receipts',
    header: 'Arriving',
    align: 'right',
    render: (r) =>
      r.receipts ? <span className="erp-num">{formatQuantity(r.receipts)}</span> : dash,
  },
  {
    key: 'demand',
    header: 'Forecast demand',
    align: 'right',
    render: (r) => <span className="erp-num">{formatQuantity(r.demand)}</span>,
  },
  {
    key: 'closing',
    header: 'Closes with',
    align: 'right',
    render: (r) =>
      r.closing < 0 ? (
        <Chip tone="bad" icon={null} mono>
          {`Short ${formatQuantity(-r.closing)}`}
        </Chip>
      ) : (
        <span className="erp-num">{formatQuantity(r.closing)}</span>
      ),
  },
];

function Fact({ label, value }: { readonly label: string; readonly value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-edge py-1.5 last:border-b-0">
      <dt className={cn(chromeText.sm, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'erp-num m-0 text-ink')}>{value}</dd>
    </div>
  );
}

/**
 * What to buy, and when, to serve the published demand forecasts
 * (`planReplenishment`). Each product is projected day by day from its stock,
 * its open purchase orders and its forecast; the ticked ones become one draft
 * purchase order per supplier and warehouse.
 */
export default function ReplenishmentPlanPage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [serviceLevel, setServiceLevel] = useScreenPref<ServiceLevel>('serviceLevel', '95', {
    allowed: SERVICE_LEVELS,
  });
  const [cycle, setCycle] = useScreenPref<Cycle>('cycleDays', '30', { allowed: CYCLES });
  const [showCovered, setShowCovered] = useScreenPref<boolean>('showCovered', false);
  const [unpicked, setUnpicked] = useState<ReadonlySet<string>>(new Set());
  const [open, setOpen] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const resource = useErpResource(`${PLAN_KEY}:${serviceLevel}:${cycle}`, (signal) =>
    callErpFunction<ReplenishmentPlan>(
      'planReplenishment',
      { service_level: Number(serviceLevel), cycle_days: Number(cycle) },
      signal,
    ),
  );
  const plan = resource.data;
  const items = useMemo(() => plan?.items ?? [], [plan]);
  const rows = useMemo(
    () => (showCovered ? items : items.filter((item) => item.urgency !== 'covered')),
    [items, showCovered],
  );
  const totals = useMemo(() => planTotals(items), [items]);
  const labels = useRefLabels(REF_FIELDS, items as unknown as readonly ErpRecord[]);
  const picked = useMemo(() => {
    const out = defaultPicked(items);
    for (const key of unpicked) out.delete(key);
    return out;
  }, [items, unpicked]);
  const groups = useMemo(() => draftGroups(items, picked), [items, picked]);
  const draftValue = groups.reduce((sum, group) => sum + group.value, 0);
  const mayDraft = can('purchaseorder:create');
  const openItem = items.find((item) => item.model_id === open);

  const toggle = (key: string) =>
    setUnpicked((current) => {
      const next = new Set(current);
      if (picked.has(key)) next.add(key);
      else next.delete(key);
      return next;
    });
  const pickable = rows.filter((item) => needsOrder(item) && item.supplier_id);
  const toggleAll = () =>
    setUnpicked((current) => {
      const next = new Set(current);
      const all = pickable.every((item) => picked.has(item.model_id));
      for (const item of pickable) {
        if (all) next.add(item.model_id);
        else next.delete(item.model_id);
      }
      return next;
    });

  const draft = async () => {
    setBusy(true);
    setError(null);
    const today = localIsoDay();
    let orders = 0;
    try {
      for (const group of groups) {
        await createEntity('PurchaseOrder', {
          supplier_id: group.supplierId,
          ...(group.warehouseId ? { warehouse_id: group.warehouseId } : {}),
          status: 'draft',
          currency,
          issued_at: today,
          ...(group.leadTimeDays > 0 ? { expected_at: addDays(today, group.leadTimeDays) } : {}),
          notes: 'Drafted from the replenishment plan.',
          items: group.lines,
        });
        orders += 1;
      }
      toast.push(`${orders} draft ${orders === 1 ? 'order' : 'orders'} created`, 'success');
    } catch (cause) {
      setError(
        `${orders > 0 ? `${orders} draft ${orders === 1 ? 'order was' : 'orders were'} created before this failed. ` : ''}${
          cause instanceof Error ? cause.message : 'The purchase orders were not drafted.'
        }`,
      );
    } finally {
      // A draft counts as on order: the plan must be read again either way.
      invalidateErpResources('entity:PurchaseOrder');
      invalidateErpResources(PLAN_KEY);
      setUnpicked(new Set());
      setBusy(false);
    }
  };

  const columns: readonly DataTableColumn<ReplenishmentItem>[] = [
    {
      key: 'product',
      header: 'Product',
      render: (item) => (
        <span className="text-ink">
          {item.product_name}
          {item.sku && <span className="text-ink3"> · {item.sku}</span>}
          {item.warehouse_id && (
            <span className="text-ink3"> · {labels.get(item.warehouse_id) ?? 'One warehouse'}</span>
          )}
        </span>
      ),
    },
    {
      key: 'urgency',
      header: 'Status',
      render: (item) => (
        <Chip tone={URGENCY[item.urgency].tone} icon={null}>
          {item.expedite && !needsOrder(item) ? 'Expedite' : URGENCY[item.urgency].label}
        </Chip>
      ),
    },
    {
      key: 'order_by',
      header: 'Order by',
      render: (item) => (item.order_by ? dayLongLabel(item.order_by) : dash),
    },
    { key: 'cover', header: 'Stock lasts', render: (item) => coverLabel(item) },
    {
      key: 'available',
      header: 'Available',
      align: 'right',
      render: (item) => <span className="erp-num">{formatQuantity(item.available)}</span>,
    },
    {
      key: 'on_order',
      header: 'On order',
      align: 'right',
      render: (item) =>
        item.on_order ? <span className="erp-num">{formatQuantity(item.on_order)}</span> : dash,
    },
    {
      key: 'quantity',
      header: 'Order',
      align: 'right',
      render: (item) =>
        needsOrder(item) ? (
          <span className="erp-num font-semibold text-ink">
            {formatQuantity(item.suggested_quantity)}
          </span>
        ) : (
          dash
        ),
    },
    {
      key: 'value',
      header: 'Value',
      align: 'right',
      render: (item) =>
        needsOrder(item) ? <span className="erp-num">{money(item.suggested_value)}</span> : dash,
    },
    {
      key: 'supplier',
      header: 'Supplier',
      render: (item) =>
        item.supplier_id ? (
          (labels.get(item.supplier_id) ?? 'Supplier')
        ) : (
          <span className="text-warn">None set</span>
        ),
    },
  ];

  return (
    <ErpPage
      icon={PackagePlusIcon}
      eyebrow="Demand planning"
      title="Replenishment plan"
      description="What to buy, and when, to serve the published forecasts."
      actions={
        <>
          <ButtonLink size="sm" variant="quiet" to={budgetingPath('forecast-models')}>
            Forecast models
          </ButtonLink>
          <RefreshButton loading={resource.loading} onClick={resource.reload} />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Plan settings"
          start={
            <>
              <Segments
                label="Service level"
                value={serviceLevel}
                onChange={setServiceLevel}
                options={SERVICE_LEVELS.map((value) => ({ value, label: `${value}%` }))}
              />
              <Segments
                label="Days one order covers"
                value={cycle}
                onChange={setCycle}
                options={CYCLES.map((value) => ({ value, label: `${value} days` }))}
              />
              <ErpSwitch checked={showCovered} onChange={setShowCovered} label="Covered products" />
            </>
          }
          end={
            mayDraft && groups.length > 0 ? (
              <Btn
                variant="primary"
                // The old plan stays on screen while the new one loads, and
                // when it fails to load: drafting from it again would order
                // everything twice.
                disabled={busy || resource.loading || resource.error !== null}
                onClick={() => void draft()}
              >
                {busy
                  ? 'Drafting…'
                  : `Draft ${groups.length} ${groups.length === 1 ? 'order' : 'orders'} · ${money(draftValue)}`}
              </Btn>
            ) : undefined
          }
        />
        {error && <ErpFormError>{error}</ErpFormError>}
        {resource.error !== null && plan && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-warn')}>
            Could not re-read the plan ({resource.error}). This is the plan from before: refresh
            before drafting from it.
          </p>
        )}
        {resource.error !== null && !plan && (
          <LoadFailed
            title="Could not load the plan"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {(plan || resource.loading) && (
          <KpiRow label="Plan summary">
            {plan ? (
              <>
                <StatTile
                  label="To order"
                  value={String(totals.toOrder)}
                  hint={
                    totals.overdue
                      ? `${totals.overdue} past the day to order`
                      : 'Before the next review is too late'
                  }
                  tone={totals.overdue ? 'bad' : totals.toOrder ? 'warn' : 'neutral'}
                  icon={ShoppingCartIcon}
                />
                <StatTile
                  label="Value to order"
                  value={money(totals.value)}
                  hint={`Covers ${plan.cycle_days} days at ${plan.service_level}% service`}
                  icon={WalletIcon}
                />
                <StatTile
                  label="To expedite"
                  value={String(totals.expedite)}
                  hint="On order, arriving too late"
                  tone={totals.expedite ? 'warn' : 'neutral'}
                  icon={TruckIcon}
                />
                <StatTile
                  label="Covered"
                  value={String(totals.covered)}
                  hint={`Of ${items.length} planned ${items.length === 1 ? 'product' : 'products'}`}
                  tone="good"
                  icon={PackageCheckIcon}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {plan && plan.unpublished > 0 && (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            {plan.unpublished === 1
              ? '1 trained forecast is not published and is left out of the plan.'
              : `${plan.unpublished} trained forecasts are not published and are left out of the plan.`}
          </p>
        )}
        {plan && plan.outdated > 0 && (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            {plan.outdated === 1
              ? '1 published forecast is left out: its product or warehouse changed since it was trained. Retrain it.'
              : `${plan.outdated} published forecasts are left out: their product or warehouse changed since they were trained. Retrain them.`}
          </p>
        )}
        {plan?.truncated && (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            There are more published forecasts than one plan reads; the rest are not shown.
          </p>
        )}
        {(plan || resource.loading) && (
          <DataTable
            label="Replenishment plan"
            columns={columns}
            rows={rows}
            rowKey={itemKey}
            loading={resource.loading && !plan}
            failed={resource.error !== null}
            onRowActivate={(item) => setOpen(item.model_id)}
            activeKey={open ?? undefined}
            {...(mayDraft
              ? {
                  selection: {
                    selected: picked,
                    onToggle: (key: string) => toggle(key),
                    onToggleAll: toggleAll,
                  },
                }
              : {})}
            empty={
              items.length === 0
                ? {
                    icon: <CalendarClockIcon />,
                    title: 'No published forecasts',
                    hint: 'The plan reads published demand forecasts. Train a forecast model for a product, then publish it.',
                    action: (
                      <ButtonLink variant="primary" to={budgetingPath('forecast-models')}>
                        Forecast models
                      </ButtonLink>
                    ),
                  }
                : {
                    icon: <PackageCheckIcon />,
                    title: 'Everything is covered',
                    hint: 'Stock and open orders serve every published forecast.',
                  }
            }
          />
        )}
      </ErpStack>
      <Sheet
        open={openItem !== undefined}
        onClose={() => setOpen(null)}
        title={openItem?.product_name ?? ''}
        subtitle={
          openItem
            ? [
                openItem.sku,
                openItem.warehouse_id ? labels.get(openItem.warehouse_id) : 'All warehouses',
                `From “${openItem.model_name}”`,
              ]
                .filter(Boolean)
                .join(' · ')
            : undefined
        }
      >
        {openItem && (
          <div className="flex flex-col gap-4 p-4">
            {itemWarnings(openItem).map((warning) => (
              <p key={warning} className={cn(chromeText.sm, 'm-0 text-warn')}>
                {warning}
              </p>
            ))}
            <dl className="m-0">
              <Fact label="Status" value={URGENCY[openItem.urgency].label} />
              <Fact
                label="Order"
                value={
                  needsOrder(openItem)
                    ? `${formatQuantity(openItem.suggested_quantity)} · ${money(openItem.suggested_value)}`
                    : openItem.expedite
                      ? 'Nothing more: expedite what is on order'
                      : needsAction(openItem) && openItem.capped
                        ? 'Nothing more: the maximum stock is reached'
                        : 'Nothing yet'
                }
              />
              <Fact
                label="Order by"
                value={openItem.order_by ? dayLongLabel(openItem.order_by) : '—'}
              />
              <Fact
                label="Runs out"
                value={openItem.stockout ? dayLongLabel(openItem.stockout) : 'Not within the plan'}
              />
              <Fact label="Forecast demand a day" value={formatQuantity(openItem.daily_demand)} />
              <Fact
                label="On hand · reserved"
                value={`${formatQuantity(openItem.on_hand)} · ${formatQuantity(openItem.reserved)}`}
              />
              <Fact label="On order" value={formatQuantity(openItem.on_order)} />
              <Fact
                label="Lead time"
                value={openItem.lead_time_set ? `${openItem.lead_time_days} days` : 'Not set'}
              />
              <Fact label="Safety stock" value={formatQuantity(openItem.safety_stock)} />
              <Fact label="Reorder point" value={formatQuantity(openItem.reorder_point)} />
              <Fact label="Order up to" value={formatQuantity(openItem.order_up_to)} />
            </dl>
            <DataTable
              label="Projected stock per period"
              columns={PROJECTION_COLUMNS}
              rows={openItem.projection}
              rowKey={projectionKey}
              empty={{ icon: <CalendarClockIcon />, title: 'No forecast periods ahead' }}
            />
            <ButtonLink
              variant="quiet"
              to={budgetingPath('forecast', `id=${encodeURIComponent(openItem.model_id)}`)}
            >
              Open the forecast
            </ButtonLink>
          </div>
        )}
      </Sheet>
    </ErpPage>
  );
}
