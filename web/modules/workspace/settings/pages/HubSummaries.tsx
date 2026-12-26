import type { ReactNode } from 'react';
import { Meter, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatList, formatPercent } from '@erp/kit/format';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { countApps, groupApps } from '../lib/apps';
import { currentRuleValues, ruleGroup } from '../lib/storeRules';
import { companyProfilePath, unreadableHint } from '../lib/common';
import {
  FISCAL_MONTHS,
  missingPostingAccounts,
  postingState,
  readFinanceForm,
} from '../lib/financeSettings';
import {
  currentSettingValues,
  customizedKeys,
  describeSetting,
  type ModuleSettingsSchema,
} from '../lib/settingsSchema';
import { DATE_STYLES, LOCALE_OPTIONS, readPreferences } from '../lib/preferences';
import { TENDERS } from '../lib/posSettings';
import {
  useAppCatalogue,
  useCompanyRecord,
  useMe,
  useModuleSettingsRows,
  useModulesOn,
  usePostingAccounts,
} from '../lib/data';
import { useSetupChecklist } from '../hooks/useSetupChecklist';

/*
 * The settings hub's card summaries and tiles. Each reads the same cache
 * entry its page reads, so opening a card shows what the summary said.
 */

const STOCK = ruleGroup('inventory');
const TILL = ruleGroup('pos');

interface Resource {
  readonly loading: boolean;
  readonly error: string | null;
}

/** A card's one-line summary: a skeleton while loading, a hint when it cannot be read. */
function Summary({
  resource,
  children,
}: {
  readonly resource: Resource;
  readonly children: ReactNode;
}) {
  if (children !== null && children !== undefined && children !== false) {
    return <span className="block truncate">{children}</span>;
  }
  if (resource.error) return <span className="text-ink3">Open to see</span>;
  return <Skeleton className="h-3.5 w-32" />;
}

export function SetupSummary() {
  const { progress, ready, error, loading } = useSetupChecklist();
  return (
    <Summary resource={{ loading, error }}>
      {ready && (
        <span className="flex items-center gap-2">
          <span className="shrink-0 tabular-nums">{`${formatCount(progress.done)} of ${countOf(progress.total, 'step')} done`}</span>
          <Meter
            value={progress.done}
            max={Math.max(progress.total, 1)}
            tone="accent"
            height={4}
            label="Set-up progress"
          />
        </span>
      )}
    </Summary>
  );
}

export function CompanySummary() {
  const company = useErpCompany();
  return (
    <Summary resource={{ loading: !company, error: null }}>
      {company && [company.name, company.currency, company.timezone].filter(Boolean).join(' · ')}
    </Summary>
  );
}

export function AppsSummary() {
  const apps = useAppCatalogue(true);
  const counts = apps.data ? countApps(groupApps(apps.data)) : null;
  return (
    <Summary resource={apps}>
      {counts && `${countOf(counts.on, 'app')} on · ${formatCount(counts.available)} more to add`}
    </Summary>
  );
}

export function FinanceSummary({ canAccounts }: { readonly canAccounts: boolean }) {
  const company = useErpCompany();
  const record = useCompanyRecord(company?.id);
  const posting = usePostingAccounts(canAccounts);
  const form = record.data ? readFinanceForm(record.data) : null;
  const missing = posting.data ? missingPostingAccounts(posting.data) : null;
  const state = posting.data ? postingState(posting.data) : null;
  return (
    <Summary resource={record}>
      {form &&
        [
          `Year from ${FISCAL_MONTHS[form.fiscalYearStart - 1]}`,
          missing === null
            ? null
            : state === 'empty'
              ? 'No default accounts yet'
              : missing > 0
                ? `${countOf(missing, 'default account')} to set`
                : 'Default accounts set',
        ]
          .filter(Boolean)
          .join(' · ')}
    </Summary>
  );
}

export function StockSummary() {
  const rows = useModuleSettingsRows('inventory');
  const v = rows.data ? currentRuleValues(STOCK, rows.data.rows ?? []) : null;
  return (
    <Summary resource={rows}>
      {v &&
        `Below-zero sales ${v['negative_stock'] === true ? 'allowed' : 'refused'} · carts hold ${formatCount(Number(v['reservation_minutes']))} min`}
    </Summary>
  );
}

export function TillSummary() {
  const rows = useModuleSettingsRows('pos');
  const v = rows.data ? currentRuleValues(TILL, rows.data.rows ?? []) : null;
  const takes = v
    ? TENDERS.filter((t) => v[t.rule] !== false).map((t) => t.label.toLowerCase())
    : [];
  return (
    <Summary resource={rows}>
      {v &&
        `Takes ${formatList(takes) || 'nothing'} · returns within ${countOf(Number(v['return_window_days']), 'day')}`}
    </Summary>
  );
}

export function ModuleSummary({ schema }: { readonly schema: ModuleSettingsSchema }) {
  const rows = useModuleSettingsRows(schema.category);
  const values = rows.data ? currentSettingValues(schema, rows.data.rows ?? []) : null;
  const changed = values ? customizedKeys(schema, values).length : 0;
  const first = schema.sections[0]?.fields[0];
  return (
    <Summary resource={rows}>
      {values &&
        first &&
        `${first.label}: ${describeSetting(first, values[first.key] ?? first.defaultValue)} · ${changed === 0 ? 'all defaults' : `${formatCount(changed)} changed`}`}
    </Summary>
  );
}

export function PreferencesSummary() {
  const me = useMe();
  const prefs = me.data ? readPreferences(me.data['app_settings']) : null;
  return (
    <Summary resource={me}>
      {prefs &&
        `${LOCALE_OPTIONS.find((o) => o.value === prefs.locale)?.label ?? prefs.locale} · ${DATE_STYLES.find((d) => d.value === prefs.dateStyle)?.label ?? ''} dates`}
    </Summary>
  );
}

export function ProfileSummary() {
  const me = useMe();
  const name = typeof me.data?.['full_name'] === 'string' ? me.data['full_name'] : '';
  const email = typeof me.data?.['email'] === 'string' ? me.data['email'] : '';
  return (
    <Summary resource={me}>
      {me.data && ([name, email].filter(Boolean).join(' · ') || 'Your account')}
    </Summary>
  );
}

/** The hub's tiles: set-up progress, apps, default accounts and the books' currency. */
export function HubKpis({
  canAccounts,
  canApps,
}: {
  readonly canAccounts: boolean;
  readonly canApps: boolean;
}) {
  const setup = useSetupChecklist();
  const apps = useAppCatalogue(canApps);
  const posting = usePostingAccounts(canAccounts);
  const company = useErpCompany();
  const accountingOn = useModulesOn()(['accounting']);
  const counts = apps.data ? countApps(groupApps(apps.data)) : null;
  const missing = posting.data ? missingPostingAccounts(posting.data) : 0;
  const state = posting.data ? postingState(posting.data) : null;
  return (
    <KpiRow label="Settings summary" busy={setup.loading || apps.loading || posting.loading}>
      {setup.ready ? (
        <StatTile
          label="Set-up"
          value={formatPercent(setup.progress.percent, 0)}
          hint={`${formatCount(setup.progress.done)} of ${countOf(setup.progress.total, 'step')}`}
          tone={setup.progress.percent === 100 ? 'good' : 'neutral'}
          to={erpModulePath('settings', 'getting-started')}
        />
      ) : setup.error ? (
        <StatTile
          label="Set-up"
          value="—"
          hint="Could not load"
          to={erpModulePath('settings', 'getting-started')}
        />
      ) : (
        <StatTileSkeleton />
      )}
      {counts || apps.error || !canApps ? (
        <StatTile
          label="Apps on"
          value={counts ? formatCount(counts.on) : '—'}
          hint={
            counts
              ? `${formatCount(counts.available)} more available`
              : canApps
                ? unreadableHint(apps.errorStatus)
                : 'No access'
          }
          to={canApps ? erpModulePath('settings', 'apps') : undefined}
        />
      ) : (
        <StatTileSkeleton />
      )}
      {!canAccounts || posting.data || posting.error ? (
        <StatTile
          label="Default accounts"
          value={
            posting.data
              ? `${formatCount(posting.data.length - missing)} / ${formatCount(posting.data.length)}`
              : '—'
          }
          hint={
            !posting.data
              ? canAccounts
                ? unreadableHint(posting.errorStatus)
                : accountingOn
                  ? 'No access'
                  : 'Accounting is off'
              : state === 'empty'
                ? 'No posting profile yet'
                : missing > 0
                  ? `${formatCount(missing)} to set`
                  : 'All set'
          }
          tone={!posting.data ? 'neutral' : state === 'complete' ? 'good' : 'warn'}
          to={canAccounts ? erpModulePath('settings', 'finance') : undefined}
        />
      ) : (
        <StatTileSkeleton />
      )}
      {company ? (
        <StatTile
          label="Books kept in"
          value={company.currency ?? '—'}
          hint={company.timezone ?? 'No time zone'}
          to={companyProfilePath(company.id)}
        />
      ) : (
        <StatTileSkeleton />
      )}
    </KpiRow>
  );
}
