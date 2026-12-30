import { useMemo } from 'react';
import {
  AlertTriangleIcon,
  BoxesIcon,
  PackageSearchIcon,
  ScaleIcon,
  WarehouseIcon,
} from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow } from '@erp/components/HubParts';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { currentRuleValues, ruleGroup } from '../lib/storeRules';
import { RECEIVING_SETTINGS } from '../lib/settingsSchema';
import { isRefused, readTimes, unreadableHint } from '../lib/common';
import { RulesForm } from '../components/RulesForm';
import { ReceivingSummary } from '../components/ReceivingSummary';
import { SchemaSettingsForm } from '../components/SchemaSettingsForm';
import { BusinessSettingsLayout, SettingsGroup } from '../components/BusinessSettingsLayout';
import { AppOffState, type SettingsLink } from '../components/SettingsParts';
import { useModuleSettingsRows, useModulesOn } from '../lib/data';
import { useSettingFocus } from '../components/useSettingFocus';
import { useSettingsRefresh } from '../components/useSettingsRefresh';

const STOCK = ruleGroup('inventory');
const PURCHASING = ruleGroup('purchasing');
const STOCK_SECTION = { id: 'inv-stock', label: 'Stock' } as const;
const RECEIVING_SECTION = { id: 'inv-receiving', label: 'Receiving' } as const;
const WAREHOUSES = erpModulePath('inventory', 'warehouses');
const LOW_STOCK = erpModulePath('inventory', 'low-stock');

const LINKS: readonly SettingsLink[] = [
  {
    to: WAREHOUSES,
    label: 'Warehouses',
    description: 'Where stock is kept and received.',
    icon: WarehouseIcon,
  },
  {
    to: LOW_STOCK,
    label: 'Low stock',
    description: 'Items at or below their reorder level.',
    icon: AlertTriangleIcon,
  },
  {
    to: erpModulePath('catalog', 'products'),
    label: 'Products',
    description: 'A product’s own reorder level and below-zero opt-out.',
    icon: PackageSearchIcon,
  },
  {
    to: erpModulePath('inventory', 'adjustments'),
    label: 'Stock adjustments',
    description: 'Adjustments waiting for approval.',
    icon: ScaleIcon,
  },
];

/**
 * Settings → Inventory (`/erp/settings/inventory`): the stock rules the till
 * and counts follow, what a goods receipt leaves behind, and where receipts
 * go (`getModuleSettings` / `saveModuleSettings`, categories `inventory` and
 * `purchasing`).
 */
export default function InventorySettingsPage() {
  useSettingFocus();
  const { canOpen } = useErpConfiguration();
  const can = useErpCan();
  const has = useModulesOn();
  const inventory = has(STOCK.backendModules);
  const purchasing = has(PURCHASING.backendModules);
  const stock = useModuleSettingsRows(inventory ? 'inventory' : null);
  const receiving = useModuleSettingsRows(inventory && purchasing ? PURCHASING.category : null);
  const values = useMemo(
    () =>
      stock.data && !stock.lastError && !stock.error
        ? currentRuleValues(STOCK, stock.data.rows ?? [])
        : null,
    [stock.data, stock.lastError, stock.error],
  );
  const canSeeWarehouses = inventory && can('warehouse:view');
  const canSeeStock = inventory && can('stocklevel:view');
  const warehouses = useReviewResource(
    canSeeWarehouses ? 'settings:warehouse-count' : null,
    async (signal) => (await listEntities('Warehouse', { size: 1, fields: ['id'], signal })).total,
  );
  const lowStock = useReviewResource(
    canSeeStock ? 'settings:low-stock-count' : null,
    async (signal) => {
      const res = await callErpFunction<{ count?: number; items?: unknown[] } | null>(
        'getLowStockItems',
        { limit: 1 },
        signal,
      );
      if (typeof res?.count !== 'number') throw new Error('Low-stock count unavailable.');
      return res.count;
    },
  );
  const reads = [
    stock,
    ...(purchasing ? [receiving] : []),
    ...(canSeeWarehouses ? [warehouses] : []),
    ...(canSeeStock ? [lowStock] : []),
  ];
  const busy = reads.some((read) => read.loading);

  const { formKey, refresh } = useSettingsRefresh(() => {
    invalidateErpResources('settings:rules:inventory');
    invalidateErpResources('settings:rules:purchasing');
    warehouses.reload();
    lowStock.reload();
  });

  return (
    <ErpPage
      size="default"
      icon={BoxesIcon}
      eyebrow="Settings"
      title="Inventory settings"
      description="How stock moves at the till and in counts, barcodes, and what receiving does."
      actions={<RefreshButton loading={busy} onClick={refresh} updatedAt={readTimes(reads)} />}
    >
      {!inventory ? (
        <AppOffState
          icon={<BoxesIcon />}
          title="Inventory is off"
          hint="Turn on Inventory in Apps to set its rules."
        />
      ) : (
        <BusinessSettingsLayout
          moduleId="inventory"
          sections={purchasing ? [STOCK_SECTION, RECEIVING_SECTION] : [STOCK_SECTION]}
          links={LINKS}
        >
          <SettingsGroup id={STOCK_SECTION.id} title={STOCK_SECTION.label}>
            <RulesForm key={formKey} group={STOCK} level={3} />
          </SettingsGroup>
          {purchasing && (
            <SettingsGroup id={RECEIVING_SECTION.id} title={RECEIVING_SECTION.label}>
              {receiving.data && !receiving.lastError && !receiving.error && (
                <ReceivingSummary settings={receiving.data} />
              )}
              <RulesForm key={`rules:${formKey}`} group={PURCHASING} level={3} />
              <SchemaSettingsForm
                key={`warehouse:${formKey}`}
                schema={RECEIVING_SETTINGS}
                level={3}
                quietFailure
              />
            </SettingsGroup>
          )}
          <KpiRow label="Inventory summary" busy={busy}>
            {!canSeeWarehouses ? null : warehouses.data !== undefined || warehouses.error ? (
              <StatTile
                label="Warehouses"
                value={warehouses.data === undefined ? '—' : formatCount(warehouses.data)}
                hint={
                  warehouses.data === undefined
                    ? unreadableHint(warehouses.errorStatus)
                    : warehouses.lastError
                      ? 'Last available count'
                      : 'On file'
                }
                to={!canOpen || canOpen(WAREHOUSES) ? WAREHOUSES : undefined}
              />
            ) : (
              <StatTileSkeleton />
            )}
            {!canSeeStock ? null : lowStock.data !== undefined || lowStock.error ? (
              <StatTile
                label="Low stock"
                value={lowStock.data === undefined ? '—' : formatCount(lowStock.data)}
                hint={
                  lowStock.data === undefined
                    ? unreadableHint(lowStock.errorStatus)
                    : lowStock.lastError
                      ? 'Last available count'
                      : 'At or below reorder level'
                }
                tone={(lowStock.data ?? 0) > 0 ? 'warn' : 'neutral'}
                to={
                  (lowStock.data === undefined && isRefused(lowStock.errorStatus)) ||
                  (canOpen && !canOpen(LOW_STOCK))
                    ? undefined
                    : LOW_STOCK
                }
              />
            ) : (
              <StatTileSkeleton />
            )}
            {values ? (
              <>
                <StatTile
                  label="Sell below zero"
                  value={values['negative_stock'] === true ? 'Allowed' : 'Refused'}
                  hint="Products may opt out"
                  tone={values['negative_stock'] === true ? 'warn' : 'good'}
                />
                <StatTile
                  label="Till cart holds stock"
                  value={`${formatCount(Number(values['reservation_minutes']))} min`}
                  hint={values['blind_counts'] === true ? 'Blind counts on' : 'Blind counts off'}
                />
                <StatTile
                  label="Default reorder level"
                  value={
                    Number(values['low_stock_threshold']) > 0
                      ? formatCount(Number(values['low_stock_threshold']))
                      : 'Off'
                  }
                  hint="For items without their own level"
                  to={canSeeStock && (!canOpen || canOpen(LOW_STOCK)) ? LOW_STOCK : undefined}
                />
                <StatTile
                  label="Adjustment approval"
                  value={
                    Number(values['adjustment_approval_qty']) > 0
                      ? formatCount(Number(values['adjustment_approval_qty']))
                      : 'By role'
                  }
                  hint="Quantity threshold"
                />
                <StatTile
                  label="In-store prefix"
                  value={String(values['barcode_prefix'] || 'None')}
                  hint={`Weighed items start with ${String(values['weighted_barcode_prefix'])}`}
                />
              </>
            ) : stock.error || stock.lastError ? null : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        </BusinessSettingsLayout>
      )}
    </ErpPage>
  );
}
