import { useMemo } from 'react';
import {
  BanknoteIcon,
  CalendarCheckIcon,
  ChefHatIcon,
  ListPlusIcon,
  MonitorIcon,
  PackageIcon,
  ReceiptIcon,
  SmartphoneIcon,
  StoreIcon,
  UsersIcon,
} from 'lucide-react';
import { Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { currentRuleValues, ruleGroup } from '../lib/storeRules';
import { TENDERS, readRegisters } from '../lib/posSettings';
import { unreadableHint } from '../lib/common';
import { RulesForm } from '../components/RulesForm';
import { BusinessSettingsLayout, SettingsGroup } from '../components/BusinessSettingsLayout';
import { AppOffState, type SettingsLink } from '../components/SettingsParts';
import { useModuleSettingsRows, useModulesOn } from '../lib/data';
import { useSettingFocus } from '../components/useSettingFocus';
import { useSettingsRefresh } from '../components/useSettingsRefresh';
import { FeatureSwitches, TerminalConfigPanel } from './PosPanels';

const TILL = ruleGroup('pos');
const REGISTER_LIMIT = 100;
const SECTIONS = [
  { id: 'till-features', label: 'Till features' },
  { id: 'till-rules', label: 'Till rules' },
  { id: 'register-settings', label: 'Register settings' },
] as const;

const LINKS: readonly SettingsLink[] = [
  {
    to: erpModulePath('pos', 'registers'),
    label: 'Registers',
    description: 'Tills, their warehouse, price list and usual float.',
    icon: MonitorIcon,
  },
  {
    to: erpModulePath('pos', 'cash-reasons'),
    label: 'Cash in and out reasons',
    description: 'The reasons a cashier picks for a drop or a payout.',
    icon: BanknoteIcon,
  },
  {
    to: erpModulePath('pos', 'receipt-templates'),
    label: 'Receipt templates',
    description: 'Paper width and what each receipt prints.',
    icon: ReceiptIcon,
  },
  {
    to: erpModulePath('pos', 'modifier-groups'),
    label: 'Modifier groups',
    description: 'Hospitality add-on groups, required rules and choice limits.',
    icon: ListPlusIcon,
  },
  {
    to: erpModulePath('pos', 'modifier-options'),
    label: 'Modifier options',
    description: 'Toppings, temperatures and extra prices inside modifier groups.',
    icon: ListPlusIcon,
  },
  {
    to: erpModulePath('pos', 'kds'),
    label: 'Kitchen display',
    description: 'Station queue for kitchen, grill, bar and pastry orders.',
    icon: ChefHatIcon,
  },
  {
    to: erpModulePath('pos', 'staff'),
    label: 'Till staff',
    description: 'Who can open the till: PINs, roles, badges and registers.',
    icon: UsersIcon,
  },
  {
    to: erpModulePath('pos', 'devices'),
    label: 'Devices',
    description: 'Pair, watch and secure till devices.',
    icon: SmartphoneIcon,
  },
  {
    to: erpModulePath('pos', 'end-of-day'),
    label: 'End of day',
    description: 'The day’s takings and till differences.',
    icon: CalendarCheckIcon,
  },
  {
    to: erpModulePath('settings', 'inventory'),
    label: 'Selling below zero stock',
    description: 'Set in the Inventory settings.',
    icon: PackageIcon,
  },
];

/**
 * Settings → POS (`/erp/settings/pos`): the till features, the till rules
 * (payments, closing, discounts, voids, returns), and what each register's
 * till loads (`getPosTerminalConfig`).
 */
export default function PosSettingsPage() {
  useSettingFocus();
  const can = useErpCan();
  const posOn = useModulesOn()(['pos']);
  const rules = useModuleSettingsRows(posOn ? 'pos' : null);
  const values = useMemo(
    () => (rules.data ? currentRuleValues(TILL, rules.data.rows ?? []) : null),
    [rules.data],
  );
  const registers = useReviewResource(posOn ? 'settings:registers' : null, async (signal) => {
    const page = await listEntities('Register', {
      size: REGISTER_LIMIT,
      sort: 'name',
      fields: ['id', 'name', 'code', 'status'],
      signal,
    });
    return { total: page.total, items: readRegisters(page.items) };
  });
  const tendersOn = values ? TENDERS.filter((t) => (values[t.rule] ?? t.on) === true).length : 0;
  const registerError = registers.lastError ?? registers.error;
  const { formKey, refresh } = useSettingsRefresh(() => {
    rules.reload();
    registers.reload();
    invalidateErpResources('settings:pos-features');
    invalidateErpResources('settings:register:');
    invalidateErpResources('settings:terminal:');
  });

  return (
    <ErpPage
      size="default"
      icon={StoreIcon}
      eyebrow="Settings"
      title="POS settings"
      description="What the till takes, when a cashier needs a manager, the returns policy and till features."
      actions={<RefreshButton loading={rules.loading || registers.loading} onClick={refresh} />}
    >
      {!posOn ? (
        <AppOffState
          icon={<StoreIcon />}
          title="The till is off"
          hint="Turn on POS in Apps to set its rules."
        />
      ) : (
        <BusinessSettingsLayout moduleId="pos" sections={SECTIONS} links={LINKS}>
          <FeatureSwitches canConfigure={can('pos:configure')} />
          <SettingsGroup id="till-rules" title="Till rules">
            <RulesForm key={formKey} group={TILL} level={3} />
          </SettingsGroup>
          <div
            id={registers.data && !registerError ? undefined : 'register-settings'}
            className="scroll-mt-6"
          >
            {registerError ? (
              <LoadFailed
                title="Could not list the registers"
                error={registerError}
                onRetry={registers.reload}
              />
            ) : registers.data ? (
              <TerminalConfigPanel
                registers={registers.data.items}
                searchable={registers.data.total > registers.data.items.length}
              />
            ) : (
              <Skeleton className="h-40" ariaLabel="Loading the registers" />
            )}
          </div>
          <KpiRow label="Till summary" busy={rules.loading || registers.loading}>
            {values ? (
              <>
                <StatTile
                  label="Payment methods"
                  value={`${formatCount(tendersOn)} of ${formatCount(TENDERS.length)}`}
                  hint="Taken at the till"
                  tone={tendersOn < 2 ? 'warn' : 'neutral'}
                />
                <StatTile
                  label="Return window"
                  value={countOf(Number(values['return_window_days']), 'day')}
                  hint={`${countOf(Number(values['return_fee_free_days']), 'day')} free`}
                />
                <StatTile
                  label="Blind close"
                  value={values['blind_close'] === true ? 'On' : 'Off'}
                  hint="Closer counts without the expected cash"
                />
              </>
            ) : rules.error ? null : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
            {registers.data || registerError ? (
              <StatTile
                label="Registers"
                value={registers.data && !registerError ? formatCount(registers.data.total) : '—'}
                hint={
                  registers.data && !registerError
                    ? 'Tills on file'
                    : unreadableHint(registers.errorStatus)
                }
                to={erpModulePath('pos', 'registers')}
              />
            ) : (
              <StatTileSkeleton />
            )}
          </KpiRow>
        </BusinessSettingsLayout>
      )}
    </ErpPage>
  );
}
