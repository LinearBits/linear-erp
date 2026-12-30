import { useMemo, useRef, useState } from 'react';
import {
  CalendarClockIcon,
  PackageCheckIcon,
  PackagePlusIcon,
  ShoppingCartIcon,
  TruckIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { addDays, dayLongLabel, localIsoDay } from '@erp/kit/days';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { currencyMinorUnits, formatMoney, formatQuantity } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { callErpFunction, createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useReviewResource } from '@erp/components/useReviewResource';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ReplenishmentDetails, PlanExport } from '../components/ReplenishmentDetails';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { budgetingPath } from '../lib/presentation';
import {
  coverLabel,
  defaultPicked,
  draftGroups,
  needsOrder,
  planTotals,
  URGENCY,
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
  const [query, setQuery] = useState('');
  const [urgency, setUrgency] = useState('');
  const [supplier, setSupplier] = useState('');
  const [attempted, setAttempted] = useState<ReplenishmentPlan | undefined>();
  const submitting = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const resource = useReviewResource(`${PLAN_KEY}:${serviceLevel}:${cycle}`, (signal) =>
    callErpFunction<ReplenishmentPlan>(
      'planReplenishment',
      { service_level: Number(serviceLevel), cycle_days: Number(cycle) },
      signal,
    ),
  );
  const plan = resource.data;
  const items = useMemo(() => plan?.items ?? [], [plan]);
  const labels = useRefLabels(REF_FIELDS, items as unknown as readonly ErpRecord[]);
  const decimals = currencyMinorUnits(currency);
  const term = query.trim().toLowerCase();
  const filtered = Boolean(term || urgency || supplier);
  const rows = useMemo(
    () =>
      items.filter(
        (item) =>
          (showCovered || item.urgency !== 'covered') &&
          (!urgency || (urgency === 'expedite' ? item.expedite : item.urgency === urgency)) &&
          (!supplier ||
            (supplier === 'missing' ? !item.supplier_id : item.supplier_id === supplier)) &&
          (!term ||
            [
              item.product_name,
              item.sku,
              item.model_name,
              labels.get(item.warehouse_id),
              labels.get(item.supplier_id),
            ].some((value) => value?.toLowerCase().includes(term))),
      ),
    [items, showCovered, urgency, supplier, term, labels],
  );
  const suppliers = [...new Set(items.map((item) => item.supplier_id).filter(Boolean))];
  const totals = useMemo(() => planTotals(items, decimals), [items, decimals]);
  const stale = resource.error || resource.lastError;
  const ready = Boolean(
    plan && !plan.truncated && !resource.loading && !stale && !busy && plan !== attempted,
  );
  const picked = useMemo(() => {
    const out = defaultPicked(items);
    for (const key of unpicked) out.delete(key);
    return out;
  }, [items, unpicked]);
  const groups = useMemo(() => draftGroups(rows, picked, decimals), [rows, picked, decimals]);
  const draftValue = groups.reduce((sum, group) => sum + group.value, 0);
  const mayDraft = can('purchaseorder:create');
  const openItem = rows.find((item) => item.model_id === open);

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
    if (!ready || !mayDraft || !currency || !groups.length || submitting.current) return;
    submitting.current = true;
    setAttempted(plan);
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
      submitting.current = false;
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
          <PlanExport
            rows={rows}
            asOf={plan?.as_of ?? ''}
            labels={labels}
            decimals={decimals}
            currency={currency}
            ready={ready}
          />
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
                disabled={busy}
                onChange={setServiceLevel}
                options={SERVICE_LEVELS.map((value) => ({ value, label: `${value}%` }))}
              />
              <Segments
                label="Days one order covers"
                value={cycle}
                disabled={busy}
                onChange={setCycle}
                options={CYCLES.map((value) => ({ value, label: `${value} days` }))}
              />
              <ErpSwitch
                checked={showCovered}
                onChange={(on) => {
                  setShowCovered(on);
                  if (!on && urgency === 'covered') setUrgency('');
                }}
                label="Covered products"
              />
            </>
          }
          end={
            mayDraft && groups.length > 0 ? (
              <Btn
                variant="primary"
                // The old plan stays on screen while the new one loads, and
                // when it fails to load: drafting from it again would order
                // everything twice.
                disabled={!ready || !currency}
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
        {stale && plan && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-warn')}>
            Could not re-read the plan ({stale}). This is the plan from before: refresh before
            drafting from it.
          </p>
        )}
        {stale && !plan && (
          <LoadFailed title="Could not load the plan" error={stale} onRetry={resource.reload} />
        )}
        {items.length > 0 && (
          <ErpToolbar
            label="Replenishment filters"
            start={
              <>
                <SearchField
                  label="Find products"
                  placeholder="Product, SKU, supplier or warehouse"
                  value={query}
                  onChange={setQuery}
                />
                <select
                  className={cn(INPUT_CLS, 'w-auto')}
                  aria-label="Urgency"
                  value={urgency}
                  onChange={(e) => {
                    setUrgency(e.target.value);
                    if (e.target.value === 'covered') setShowCovered(true);
                  }}
                >
                  <option value="">All priorities</option>
                  {Object.entries(URGENCY).map(([key, value]) => (
                    <option key={key} value={key}>
                      {value.label}
                    </option>
                  ))}
                  <option value="expedite">Expedite</option>
                </select>
                <select
                  className={cn(INPUT_CLS, 'w-auto')}
                  aria-label="Filter by supplier"
                  value={supplier}
                  onChange={(e) => setSupplier(e.target.value)}
                >
                  <option value="">All suppliers</option>
                  <option value="missing">No supplier</option>
                  {suppliers.map((id) => (
                    <option key={id} value={id}>
                      {labels.get(id) ?? id}
                    </option>
                  ))}
                </select>
                {filtered && (
                  <Btn
                    variant="quiet"
                    onClick={() => {
                      setQuery('');
                      setSupplier('');
                      setUrgency('');
                    }}
                  >
                    Clear filters
                  </Btn>
                )}
              </>
            }
            end={
              filtered && (
                <span className={cn(chromeText.sm, 'text-ink3')}>
                  Only visible selections will be drafted.
                </span>
              )
            }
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
        {plan && plan === attempted && !busy && (
          <p role="status" className={cn(chromeText.sm, 'text-warn')}>
            Refresh the plan before drafting again.
          </p>
        )}
        {plan?.truncated && (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            There are more published forecasts than one plan reads. Drafting is unavailable until
            the plan is complete.
          </p>
        )}
        {(plan || resource.loading) && (
          <DataTable
            label="Replenishment plan"
            columns={columns}
            rows={rows}
            rowKey={itemKey}
            loading={resource.loading && !plan}
            failed={Boolean(stale)}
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
                    title: filtered ? 'No matching products' : 'Everything is covered',
                    hint: filtered
                      ? 'Clear the filters to see the plan.'
                      : 'Stock and open orders serve every published forecast.',
                  }
            }
          />
        )}
      </ErpStack>
      <ReplenishmentDetails
        openItem={openItem}
        onClose={() => setOpen(null)}
        labels={labels}
        money={money}
      />
    </ErpPage>
  );
}
