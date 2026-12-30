import { ClipboardListIcon, PackageCheckIcon, ShoppingCartIcon, TruckIcon } from 'lucide-react';
import { ErpPage } from '@erp/components/ErpPage';
import { RefreshButton } from '@erp/components/RefreshButton';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { BusinessSettingsLayout } from '../components/BusinessSettingsLayout';
import { ReceivingSummary } from '../components/ReceivingSummary';
import { RulesForm } from '../components/RulesForm';
import { SchemaSettingsForm } from '../components/SchemaSettingsForm';
import { AppOffState, type SettingsLink } from '../components/SettingsParts';
import { useSettingFocus } from '../components/useSettingFocus';
import { useSettingsRefresh } from '../components/useSettingsRefresh';
import { useModuleSettingsRows, useModulesOn } from '../lib/data';
import { RECEIVING_SETTINGS } from '../lib/settingsSchema';
import { ruleGroup } from '../lib/storeRules';

const PURCHASING = ruleGroup('purchasing');
const SECTIONS = [
  { id: 'receiving-policy', label: 'Receiving policy' },
  { id: 'receipt-destination', label: 'Receiving warehouse' },
] as const;

export default function PurchasingSettingsPage() {
  useSettingFocus();
  const can = useErpCan();
  const has = useModulesOn();
  const enabled = has(PURCHASING.backendModules);
  const receiving = useModuleSettingsRows(enabled ? PURCHASING.category : null);
  const { formKey, refresh } = useSettingsRefresh(receiving.reload);
  const links: SettingsLink[] = [];
  if (has(['receiving']) && can('purchaseorder:receive')) {
    links.push({
      to: erpModulePath('inventory', 'receive'),
      label: 'Receive an order',
      description: 'Apply the saved policy to an approved purchase order.',
      icon: PackageCheckIcon,
    });
  }
  if (has(['purchasing', 'vendors']) && can('vendor:view')) {
    links.push({
      to: erpModulePath('purchasing', 'suppliers'),
      label: 'Suppliers',
      description: 'Manage the companies you buy from.',
      icon: TruckIcon,
    });
  }
  if (has(['purchasing']) && can('purchaseorder:view')) {
    links.push({
      to: erpModulePath('purchasing', 'orders'),
      label: 'Purchase orders',
      description: 'Review the orders these receiving rules apply to.',
      icon: ClipboardListIcon,
    });
  }
  if (has(['inventory', 'receiving']) && can('warehouse:view')) {
    links.push({
      to: erpModulePath('inventory', 'warehouses'),
      label: 'Warehouses',
      description: 'Manage the destinations for incoming stock.',
      icon: PackageCheckIcon,
    });
  }

  return (
    <ErpPage
      size="small"
      icon={ShoppingCartIcon}
      eyebrow="Settings"
      title="Purchasing settings"
      description="Set the default receiving warehouse, over-receipt limits and supplier bill rules."
      actions={
        enabled && (
          <RefreshButton
            loading={receiving.loading}
            onClick={refresh}
            updatedAt={receiving.updatedAt}
          />
        )
      }
    >
      {enabled ? (
        <BusinessSettingsLayout moduleId="purchasing" sections={SECTIONS} links={links}>
          {receiving.data && !receiving.lastError && !receiving.error && (
            <ReceivingSummary settings={receiving.data} />
          )}
          <div id="receiving-policy" tabIndex={-1} className="scroll-mt-6">
            <RulesForm key={formKey} group={PURCHASING} />
          </div>
          <div id="receipt-destination" tabIndex={-1} className="scroll-mt-6">
            <SchemaSettingsForm
              key={formKey}
              schema={RECEIVING_SETTINGS}
              withSectionNavigation
              quietFailure
            />
          </div>
        </BusinessSettingsLayout>
      ) : (
        <AppOffState
          icon={<ShoppingCartIcon />}
          title="Purchasing is off"
          hint="Turn on Purchasing in Apps to set its rules."
        />
      )}
    </ErpPage>
  );
}
