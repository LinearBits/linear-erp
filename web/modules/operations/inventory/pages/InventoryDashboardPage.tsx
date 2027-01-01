import { useState } from 'react';
import {
  ActivityIcon,
  AlertTriangleIcon,
  BoxesIcon,
  CalculatorIcon,
  CalendarClockIcon,
  ClipboardCheckIcon,
  Grid3x3Icon,
  PackageOpenIcon,
  PackagePlusIcon,
  ReceiptIcon,
  ArrowLeftRightIcon,
  SlidersHorizontalIcon,
  TrendingUpIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  SegmentedBarSvg,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { collectPages } from '@erp/kit/collectPages';
import { formatCount, formatMoney } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useOwnBranches } from '@erp/hooks/useRoleView';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { MlInsightsPanel } from '@erp/components/charts/MlInsightsPanel';
import { HubLink, KpiRow } from '@erp/components/HubParts';
import { OverviewLinks } from '@erp/components/OverviewLinks';
import { ErpColumns, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { RefusedStockPanel } from '../components/RefusedStockPanel';
import { AdjustStockSheet } from './AdjustStockSheet';
import { refreshStock } from '../lib/fields';
import {
  DASHBOARD_RANGES,
  FlowPanel,
  LowStockPanel,
  useLowStockPreview,
  useMovementPreview,
  type DashboardRange,
} from './DashboardPanels';

interface HubStats {
  readonly total_products?: number;
  readonly low_stock_count?: number;
  readonly out_of_stock_count?: number;
  readonly total_value?: number;
  readonly valuation_currency?: string;
  readonly valuation_incomplete?: boolean;
  readonly stats_incomplete?: boolean;
}

const RANGE_VALUES: readonly DashboardRange[] = DASHBOARD_RANGES.map((r) => r.value);

const QUICK_LINKS: readonly {
  readonly path: string;
  readonly label: string;
  readonly icon: LucideIcon;
  readonly permission: string;
}[] = [
  { path: 'matrix', label: 'Stock by warehouse', icon: Grid3x3Icon, permission: 'stocklevel:view' },
  {
    path: 'count',
    label: 'Count stock',
    icon: ClipboardCheckIcon,
    permission: 'stockcount:create',
  },
  { path: 'flow', label: 'Stock flow', icon: ActivityIcon, permission: 'stockmovement:view' },
  { path: 'expiry', label: 'Expiry', icon: CalendarClockIcon, permission: 'batch:view' },
  {
    path: 'adjust',
    label: 'Adjust stock',
    icon: SlidersHorizontalIcon,
    permission: 'stocklevel:edit',
  },
  {
    path: 'new-transfer',
    label: 'New transfer',
    icon: ArrowLeftRightIcon,
    permission: 'stocktransfer:create',
  },
  {
    path: 'receive',
    label: 'Receive an order',
    icon: PackageOpenIcon,
    permission: 'purchaseorder:receive',
  },
  {
    path: 'quick-receive',
    label: 'Receive without an order',
    icon: PackagePlusIcon,
    permission: 'stocklevel:edit',
  },
  {
    path: 'valuation',
    label: 'Stock valuation',
    icon: CalculatorIcon,
    permission: 'inventory_reports:view',
  },
  {
    path: 'cogs',
    label: 'Cost of goods sold',
    icon: TrendingUpIcon,
    permission: 'inventory_reports:view',
  },
  { path: 'landed-costs', label: 'Landed costs', icon: ReceiptIcon, permission: 'landedcost:view' },
];

/** `/erp/inventory`: stock value, what is running low, and how stock moved (linear-erp inventory hub). */
export default function InventoryDashboardPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const [range, setRange] = useScreenPref<DashboardRange>('range', '14', {
    allowed: RANGE_VALUES,
  });
  const [chosenWarehouse, setWarehouseId] = useQueryParam('warehouse', '');
  const ownBranches = useOwnBranches();
  // The server totals one branch at a time for somebody held to several.
  const warehouseId =
    chosenWarehouse && (!ownBranches.length || ownBranches.includes(chosenWarehouse))
      ? chosenWarehouse
      : (ownBranches[0] ?? '');
  const [pickedWarehouse, setPickedWarehouse] = useState(false);
  const [allShortcutsOpen, setAllShortcutsOpen] = useScreenPref<boolean>('shortcutsAll', false);
  const [adjustOpen, setAdjustOpen] = useState(false);
  const canSeeWarehouses = can('warehouse:view');
  const canSeeMovements = can('stockmovement:view');
  const flow = useMovementPreview(range, warehouseId, canSeeMovements);
  const low = useLowStockPreview();

  const stats = useReviewResource(`entity:StockLevel:hub:${warehouseId}`, (signal) =>
    callErpFunction<HubStats>(
      'getInventoryHubStats',
      warehouseId ? { warehouse_id: warehouseId } : {},
      signal,
    ),
  );
  const warehouses = useReviewResource(
    canSeeWarehouses ? 'entity:Warehouse:dashboard' : null,
    (signal) =>
      collectPages((page, size) =>
        listEntities('Warehouse', {
          page,
          size,
          sort: 'name',
          filter: { is_active: true },
          fields: ['id', 'name', 'code'],
          signal,
        }),
      ),
  );

  const s = stats.data;
  const statsError = stats.lastError || stats.error;
  const warehouseName = (warehouse: Record<string, unknown>) =>
    str(warehouse['name']) || str(warehouse['code']) || 'Warehouse';
  const warehouseRows = (warehouses.data?.items ?? []).filter(
    (row) => !ownBranches.length || ownBranches.includes(String(row.id)),
  );
  const warehouseError = warehouses.lastError || warehouses.error;
  const matrixPath = erpModulePath('inventory', 'matrix');
  const matrixLink = warehouseId
    ? `${matrixPath}?warehouse=${encodeURIComponent(warehouseId)}`
    : matrixPath;
  const selectedWarehouse = warehouseRows.find((w) => String(w.id) === warehouseId);
  const warehouseLabel = selectedWarehouse
    ? warehouseName(selectedWarehouse)
    : 'Selected warehouse';
  const scopedCount = (value: number | undefined) =>
    !s?.stats_incomplete && typeof value === 'number' ? formatCount(value) : '—';
  const money = (value: number) => formatMoney(value, s?.valuation_currency || currency);
  const links = QUICK_LINKS.filter((l) => can(l.permission));

  return (
    <ErpPage
      size="full"
      icon={BoxesIcon}
      eyebrow="Inventory"
      title="Inventory"
      description="What your stock is worth, what is running low, and how stock moved in and out."
      actions={
        <>
          {(warehouseId || (canSeeWarehouses && warehouseRows.length > 0)) && (
            <label className="flex items-center gap-1.5">
              <span className="sr-only">Warehouse</span>
              <select
                className={cn(INPUT_CLS, 'w-auto max-w-48')}
                value={warehouseId}
                onChange={(e) => {
                  setWarehouseId(e.target.value);
                  setPickedWarehouse(true);
                }}
              >
                {!ownBranches.length && <option value="">All warehouses</option>}
                {warehouseId && !selectedWarehouse && (
                  <option value={warehouseId}>{warehouseLabel}</option>
                )}
                {warehouseRows.map((w) => (
                  <option key={String(w.id)} value={String(w.id)}>
                    {warehouseName(w)}
                  </option>
                ))}
              </select>
            </label>
          )}
          <RefreshButton
            loading={stats.loading || low.loading || flow.movements.loading || warehouses.loading}
            onClick={() => {
              refreshStock();
              if (canSeeWarehouses) warehouses.reload();
            }}
            updatedAt={[
              stats.updatedAt,
              low.updatedAt,
              canSeeMovements ? flow.movements.updatedAt : false,
              canSeeWarehouses ? warehouses.updatedAt : false,
            ]}
          />
        </>
      }
    >
      <ErpStack>
        {s?.stats_incomplete && (
          <p className={cn(chromeText.xs, 'rounded-[var(--radius)] bg-warnbg px-3 py-2 text-warn')}>
            Some counts could not be totalled just now; refresh in a moment.
          </p>
        )}
        {warehouses.data?.truncated && (
          <p className={cn(chromeText.xs, 'text-warn')}>
            Only the first {formatCount(warehouseRows.length)} warehouses are available in the
            picker.
          </p>
        )}
        {warehouseError && (
          <LoadFailed
            quiet
            what="the warehouse list"
            error={warehouseError}
            onRetry={warehouses.reload}
            retryLabel="Retry warehouses"
          />
        )}
        {statsError && (
          <LoadFailed
            quiet={Boolean(s) || pickedWarehouse}
            what="the inventory figures"
            error={statsError}
            onRetry={stats.reload}
            retryLabel="Retry"
          />
        )}
        {links.length > 0 && (
          <StudioQuickActions
            label="Inventory quick actions"
            actions={
              links.slice(0, 7).map((l) => ({
                id: l.path,
                label: l.label,
                icon: l.icon,
                ...(l.path === 'adjust'
                  ? { onClick: () => setAdjustOpen(true) }
                  : { to: erpModulePath('inventory', l.path) }),
                primary: l.path === 'count',
              })) satisfies StudioQuickAction[]
            }
          />
        )}
        {!s ? (
          statsError ? null : (
            <KpiStripSkeleton />
          )
        ) : (
          <KpiRow label="Stock figures" busy={stats.loading}>
            {/* Stock value is cost data, for who may view inventory reports. */}
            {can('inventory_reports:view') && (
              <StatTile
                label="Stock value"
                value={
                  s.valuation_incomplete || typeof s.total_value !== 'number'
                    ? '—'
                    : money(s.total_value)
                }
                hint={s.valuation_incomplete ? 'Some costs are missing' : 'At moving average cost'}
              />
            )}
            <StatTile
              label="Products"
              value={scopedCount(s.total_products)}
              hint={warehouseId ? 'Stocked here' : 'In the catalog'}
            />
            <StatTile
              label="Low stock"
              value={scopedCount(s.low_stock_count)}
              hint="Products at or below reorder level"
              tone={!s.stats_incomplete && (s.low_stock_count ?? 0) > 0 ? 'warn' : 'neutral'}
              to={!warehouseId ? erpModulePath('inventory', 'low-stock') : undefined}
            />
            <StatTile
              label="Out of stock"
              value={scopedCount(s.out_of_stock_count)}
              hint="Nothing on hand"
              tone={!s.stats_incomplete && (s.out_of_stock_count ?? 0) > 0 ? 'bad' : 'neutral'}
            />
          </KpiRow>
        )}

        {can('stocklevel:view') && ownBranches.length === 0 && (
          <RefusedStockPanel canEdit={can('stocklevel:edit')} />
        )}

        {links.length > 0 && (
          <ErpSection
            title="Shortcuts"
            count={links.length}
            padded
            actions={
              links.length > 4 ? (
                <button
                  tabIndex={0}
                  type="button"
                  aria-expanded={allShortcutsOpen}
                  onClick={() => setAllShortcutsOpen(!allShortcutsOpen)}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'rounded-md border border-edge bg-panel px-2 py-0.5 font-medium text-ink2 hover:border-[var(--eh-line)] hover:text-ink pointer-coarse:min-h-11',
                  )}
                >
                  {allShortcutsOpen ? 'Show fewer' : `+${links.length - 4} more`}
                </button>
              ) : undefined
            }
          >
            <OverviewLinks label="Inventory shortcuts" compact>
              {(allShortcutsOpen ? links : links.slice(0, 4)).map((link) => (
                <HubLink
                  key={link.path}
                  to={
                    link.path === 'flow'
                      ? flow.flowLink
                      : link.path === 'matrix'
                        ? matrixLink
                        : erpModulePath('inventory', link.path)
                  }
                  icon={link.icon}
                  title={link.label}
                />
              ))}
            </OverviewLinks>
          </ErpSection>
        )}

        <ErpToolbar
          label="Movement"
          start={
            <div className="flex flex-wrap items-center gap-2.5">
              <div>
                <h2 className={cn(chromeText.sm, 'font-semibold text-ink')}>Movement</h2>
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  {warehouseId ? warehouseLabel : 'All warehouses'}
                </p>
              </div>
              {s && !s.stats_incomplete && (s.total_products ?? 0) > 0 && (
                <div className="hidden items-center gap-1.5 rounded-full border border-edge/70 bg-panel2/50 px-2 py-0.5 sm:inline-flex">
                  <span className={cn(chromeText.xs, 'font-medium text-ink3')}>Stock health</span>
                  <SegmentedBarSvg
                    width={72}
                    height={5}
                    title="Healthy vs low vs out-of-stock products"
                    // The server's low stock count includes the products that are out of stock.
                    segments={[
                      {
                        label: 'Healthy',
                        value: Math.max(
                          0,
                          (s.total_products ?? 0) -
                            Math.max(s.low_stock_count ?? 0, s.out_of_stock_count ?? 0),
                        ),
                        tone: 'good',
                      },
                      {
                        label: 'Low stock',
                        value: Math.max(0, (s.low_stock_count ?? 0) - (s.out_of_stock_count ?? 0)),
                        tone: 'warn',
                      },
                      { label: 'Out of stock', value: s.out_of_stock_count ?? 0, tone: 'bad' },
                    ]}
                  />
                </div>
              )}
            </div>
          }
          end={
            canSeeMovements && (
              <Segments
                label="Period"
                options={DASHBOARD_RANGES}
                value={range}
                onChange={setRange}
              />
            )
          }
        />

        <ErpColumns template="minmax(0, 2fr) minmax(0, 1fr)">
          {canSeeMovements ? (
            <FlowPanel preview={flow} />
          ) : (
            <ErpSection title="Stock in and out">
              <EmptyState
                icon={<AlertTriangleIcon />}
                title="Your role cannot read the stock ledger"
                hint="Ask a workspace admin for stock movement access."
              />
            </ErpSection>
          )}
          <LowStockPanel low={low} canOpenProduct={can('product:view')} />
        </ErpColumns>

        <MlInsightsPanel
          title="Inventory ML signals"
          taskPrefixes={['forecast.demand', 'inventory.', 'anomaly.']}
        />
        <CustomWidgetsSection dashboardKey="inventory" currency={currency} />
      </ErpStack>
      <AdjustStockSheet
        open={adjustOpen}
        initialWarehouse={warehouseId}
        onClose={() => setAdjustOpen(false)}
        onSaved={() => {
          setAdjustOpen(false);
          refreshStock();
        }}
      />
    </ErpPage>
  );
}
