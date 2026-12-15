import { useMemo, type ReactNode } from 'react';
import { AlertTriangle, Boxes, PackageSearch, Scale, Warehouse } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow } from '@erp/components/HubParts';
import { ErpStack, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { currentRuleValues, ruleGroup } from '../storeRules';
import { RECEIVING_SETTINGS } from '../lib/settingsSchema';
import { isRefused, readTimes, unreadableHint } from '../lib/common';
import { RulesForm } from '../components/RulesForm';
import { SchemaSettingsForm } from '../components/SchemaSettingsForm';
import { AppOffState, SettingsLinkList, type SettingsLink } from '../components/SettingsParts';
import { useModuleSettingsRows, useModulesOn } from '../data';
import { useSettingFocus } from '../components/useSettingFocus';

const STOCK = ruleGroup('inventory');
const PURCHASING = ruleGroup('purchasing');

const LINKS: readonly SettingsLink[] = [
  {
    to: erpModulePath('inventory', 'warehouses'),
    label: 'Warehouses',
    description: 'Where stock is kept and received.',
    icon: Warehouse,
  },
  {
    to: erpModulePath('inventory', 'low-stock'),
    label: 'Low stock',
    description: 'Items at or below their reorder level.',
    icon: AlertTriangle,
  },
  {
    to: erpModulePath('catalog', 'products'),
    label: 'Products',
    description: 'A product’s own reorder level and below-zero opt-out.',
    icon: PackageSearch,
  },
  {
    to: erpModulePath('inventory', 'adjustments'),
    label: 'Stock adjustments',
    description: 'Adjustments waiting for approval.',
    icon: Scale,
  },
];

/** A titled group of rule panels (the panels inside fold on their own). */
function RuleGroupBlock({
  id,
  title,
  children,
}: {
  readonly id: string;
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <ErpStack as="section" tight aria-labelledby={id}>
      <h2 id={id} className={cn(chromeText.sm, 'm-0 font-semibold text-[var(--eh-ink)]')}>
        {title}
      </h2>
      {children}
    </ErpStack>
  );
}

/**
 * Settings → Inventory (`/erp/settings/inventory`): the stock rules the till
 * and counts follow, what a goods receipt leaves behind, and where receipts
 * go (`getModuleSettings` / `saveModuleSettings`, categories `inventory` and
 * `purchasing`).
 */
export default function InventorySettingsPage() {
  useSettingFocus();
  const has = useModulesOn();
  const purchasing = has(PURCHASING.backendModules);
  const stock = useModuleSettingsRows('inventory');
  const values = useMemo(
    () => (stock.data ? currentRuleValues(STOCK, stock.data.rows ?? []) : null),
    [stock.data],
  );
  const warehouses = useErpResource(
    'settings:warehouse-count',
    async (signal) => (await listEntities('Warehouse', { size: 1, fields: ['id'], signal })).total,
  );
  const lowStock = useErpResource('settings:low-stock-count', async (signal) => {
    const res = await callErpFunction<{ count?: number; items?: unknown[] } | null>(
      'getLowStockItems',
      { limit: 1 },
      signal,
    );
    return typeof res?.count === 'number' ? res.count : (res?.items?.length ?? 0);
  });

  const refresh = () => {
    invalidateErpResources('settings:rules:inventory');
    invalidateErpResources('settings:rules:purchasing');
    warehouses.reload();
    lowStock.reload();
  };

  return (
    <ErpPage
      icon={Boxes}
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
      {!has(STOCK.backendModules) ? (
        <AppOffState
          icon={<Boxes />}
          title="Inventory is off"
          hint="Turn on Inventory in Apps to set its rules."
        />
      ) : (
        <ErpStack>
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
                to={erpModulePath('inventory', 'warehouses')}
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
                  lowStock.data === undefined && isRefused(lowStock.errorStatus)
                    ? undefined
                    : erpModulePath('inventory', 'low-stock')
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
          <SplitView
            inspectorTitle="Set up"
            inspector={<SettingsLinkList label="Inventory set-up screens" links={LINKS} />}
          >
            <ErpStack>
              <RuleGroupBlock id="inv-stock" title="Stock">
                <RulesForm group={STOCK} level={3} />
              </RuleGroupBlock>
              {purchasing && (
                <RuleGroupBlock id="inv-receiving" title="Receiving">
                  <RulesForm group={PURCHASING} level={3} />
                  <SchemaSettingsForm schema={RECEIVING_SETTINGS} level={3} quietFailure />
                </RuleGroupBlock>
              )}
            </ErpStack>
          </SplitView>
        </ErpStack>
      )}
    </ErpPage>
  );
}
