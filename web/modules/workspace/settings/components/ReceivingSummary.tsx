import { formatCount } from '@erp/kit/format';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile } from '@erp/components/charts/StatParts';
import { currentRuleValues, ruleGroup } from '../lib/storeRules';
import type { ModuleSettingsResponse } from '../lib/data';

const purchasing = ruleGroup('purchasing');

export function ReceivingSummary({ settings }: { readonly settings: ModuleSettingsResponse }) {
  const values = currentRuleValues(purchasing, settings.rows ?? []);
  const extra = Number(values['over_receipt_pct']);
  return (
    <KpiRow label="Saved purchasing policy" className="xl:grid-cols-3">
      <StatTile
        label="Receipt limit"
        value={`${formatCount(100 + extra)}%`}
        hint={`Up to ${formatCount(100 + extra)} units per 100 ordered`}
        tone={extra > 0 ? 'warn' : 'neutral'}
      />
      <StatTile
        label="Supplier bills"
        value={values['auto_bill_on_receipt'] ? 'Automatic drafts' : 'Manual'}
        hint="After receiving stock"
      />
      <StatTile
        label="Reordering"
        value={values['auto_draft_purchase_orders'] ? 'Daily drafts' : 'Manual'}
        hint="For items running low"
      />
    </KpiRow>
  );
}
