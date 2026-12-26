import { useMemo } from 'react';
import {
  AlertTriangleIcon,
  BoxesIcon,
  PackageSearchIcon,
  ScaleIcon,
  Table2Icon,
  WarehouseIcon,
} from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow } from '@erp/components/HubParts';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { currentRuleValues, ruleGroup } from '../lib/storeRules';
import { RECEIVING_SETTINGS } from '../lib/settingsSchema';
import { isRefused, readTimes, unreadableHint } from '../lib/common';
import { RulesForm } from '../components/RulesForm';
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
  {
    to: `${erpModulePath('workflow', 'logic-studio')}?rule=inventory.reorder.policy`,
    label: 'Inventory decision tables',
    description: 'Edit reorder, adjustment and receiving variance rules in Logic Studio.',
    icon: Table2Icon,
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
  const has = useModulesOn();
  const inventory = has(STOCK.backendModules);
  const purchasing = has(PURCHASING.backendModules);
  const stock = useModuleSettingsRows(inventory ? 'inventory' : null);
  const values = useMemo(
    () => (stock.data ? currentRuleValues(STOCK, stock.data.rows ?? []) : null),
    [stock.data],
  );
  const warehouses = useErpResource(
    inventory ? 'settings:warehouse-count' : null,
    async (signal) => (await listEntities('Warehouse', { size: 1, fields: ['id'], signal })).total,
  );
  const lowStock = useErpResource(inventory ? 'settings:low-stock-count' : null, async (signal) => {
    const res = await callErpFunction<{ count?: number; items?: unknown[] } | null>(
      'getLowStockItems',
      { limit: 1 },
      signal,
    );
    return typeof res?.count === 'number' ? res.count : (res?.items?.length ?? 0);
  });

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
      actions={
        <RefreshButton
          loading={stock.loading || warehouses.loading || lowStock.loading}
          onClick={refresh}
          updatedAt={readTimes([stock, warehouses, lowStock])}
        />
      }
    >
      {!inventory ? (
        <AppOffState
          icon={<BoxesIcon />}
          title="Inventory is off"
          hint="Turn on Inventory in Apps to set its rules."
        />
      ) : (
        <BusinessSettingsLayout
          sections={purchasing ? [STOCK_SECTION, RECEIVING_SECTION] : [STOCK_SECTION]}
          links={LINKS}
        >
          <SettingsGroup id={STOCK_SECTION.id} title={STOCK_SECTION.label}>
            <RulesForm key={formKey} group={STOCK} level={3} />
          </SettingsGroup>
          {purchasing && (
            <SettingsGroup id={RECEIVING_SECTION.id} title={RECEIVING_SECTION.label}>
              <RulesForm key={`rules:${formKey}`} group={PURCHASING} level={3} />
              <SchemaSettingsForm
                key={`warehouse:${formKey}`}
                schema={RECEIVING_SETTINGS}
                level={3}
                quietFailure
              />
            </SettingsGroup>
          )}
          <KpiRow
            label="Inventory summary"
            busy={stock.loading || warehouses.loading || lowStock.loading}
          >
            {warehouses.data !== undefined || warehouses.error ? (
              <StatTile
                label="Warehouses"
                value={warehouses.data === undefined ? '—' : formatCount(warehouses.data)}
                hint={
                  warehouses.data === undefined ? unreadableHint(warehouses.errorStatus) : 'On file'
                }
                to={!canOpen || canOpen(WAREHOUSES) ? WAREHOUSES : undefined}
              />
            ) : (
              <StatTileSkeleton />
            )}
            {lowStock.data !== undefined || lowStock.error ? (
              <StatTile
                label="Low stock"
                value={lowStock.data === undefined ? '—' : formatCount(lowStock.data)}
                hint={
                  lowStock.data === undefined
                    ? unreadableHint(lowStock.errorStatus)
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
              </>
            ) : stock.error ? null : (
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
