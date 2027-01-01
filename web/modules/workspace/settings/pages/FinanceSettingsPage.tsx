import {
  ArrowRightLeftIcon,
  Building2Icon,
  CalendarRangeIcon,
  FolderTreeIcon,
  LandmarkIcon,
  PercentIcon,
} from 'lucide-react';
import { Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount } from '@erp/kit/format';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpGrid } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import {
  FISCAL_MONTHS,
  agingLabels,
  missingPostingAccounts,
  postingState,
  readFinanceForm,
} from '../lib/financeSettings';
import { companyProfilePath, unreadableHint } from '../lib/common';
import { BusinessSettingsLayout, SettingsGroup } from '../components/BusinessSettingsLayout';
import { ReadOnlyNote, type SettingsLink } from '../components/SettingsParts';
import { useCompanyRecord, useModulesOn, usePostingAccounts } from '../lib/data';
import { useSettingFocus } from '../components/useSettingFocus';
import { useSettingsRefresh } from '../components/useSettingsRefresh';
import { CompanyDefaultsForm } from './FinanceDefaultsForm';
import { PostingAccountsPanel } from './FinancePostingAccounts';

const SECTIONS = [
  { id: 'posting-accounts', label: 'Default accounts' },
  { id: 'fiscal-defaults', label: 'Fiscal defaults' },
] as const;

function financeLinks(companyId: string | undefined): SettingsLink[] {
  return [
    {
      to: erpModulePath('finance', 'accounts'),
      label: 'Chart of accounts',
      description: 'Add, rename or archive accounts.',
      icon: FolderTreeIcon,
    },
    {
      to: erpModulePath('finance', 'fiscal-periods'),
      label: 'Fiscal periods',
      description: 'Create a year, close, reopen or lock periods.',
      icon: CalendarRangeIcon,
    },
    {
      to: erpModulePath('finance', 'exchange-rates'),
      label: 'Exchange rates',
      description: 'Dated rates for foreign-currency documents.',
      icon: ArrowRightLeftIcon,
    },
    {
      to: erpModulePath('settings', 'configure/tax'),
      label: 'Tax settings',
      description: 'Supplier prices and how often VAT is filed.',
      icon: PercentIcon,
    },
    {
      to: companyProfilePath(companyId),
      label: 'Company profile',
      description: 'Base currency, time zone and the details documents print.',
      icon: Building2Icon,
    },
  ];
}

/**
 * Settings → Finance (`/erp/settings/finance`): the default accounts each
 * posting books to (`getPostingAccounts` / `setPostingAccount`) and the
 * company's fiscal defaults (Company columns and `settings` jsonb), with the
 * finance set-up screens in a side panel.
 */
export default function FinanceSettingsPage() {
  useSettingFocus();
  const can = useErpCan();
  const company = useErpCompany();
  const has = useModulesOn();
  const canViewAccounts = can('account:view');
  const canEditCompany = can('companies:update');
  const record = useCompanyRecord(company?.id);
  const posting = usePostingAccounts(canViewAccounts);
  const recordError = record.lastError ?? record.error;
  const form = record.data ? readFinanceForm(record.data) : null;
  const rows = posting.data ?? [];
  const missing = missingPostingAccounts(rows);
  const state = postingState(rows);
  const { formKey, refresh } = useSettingsRefresh(() => {
    record.reload();
    posting.reload();
  });

  return (
    <ErpPage
      size="default"
      icon={LandmarkIcon}
      eyebrow="Settings"
      title="Finance settings"
      description="The accounts postings book to, the fiscal year, currencies, aging and bill terms."
      actions={
        <RefreshButton
          loading={record.loading || posting.loading}
          onClick={refresh}
          updatedAt={[record.updatedAt, posting.updatedAt]}
        />
      }
    >
      <BusinessSettingsLayout
        moduleId="finance"
        sections={SECTIONS}
        links={financeLinks(company?.id)}
      >
        <PostingAccountsPanel
          key={company?.id}
          canView={canViewAccounts}
          canEdit={can('account:edit')}
        />
        <SettingsGroup id="fiscal-defaults" title="Fiscal defaults">
          {!company ? (
            <Skeleton className="h-48" />
          ) : record.error && !record.data ? (
            <LoadFailed
              title="Could not load the company’s finance settings"
              error={record.error}
              onRetry={record.reload}
            />
          ) : !record.data ? (
            <ErpGrid min="24rem" role="status" label="Loading the fiscal defaults">
              <Skeleton className="h-56" />
              <Skeleton className="h-56" />
            </ErpGrid>
          ) : (
            <>
              {!canEditCompany && (
                <ReadOnlyNote>
                  You can see the fiscal defaults. An owner or admin can change them.
                </ReadOnlyNote>
              )}
              {recordError && (
                <RefreshFailed
                  quiet
                  what="the fiscal defaults"
                  error={recordError}
                  onRetry={refresh}
                />
              )}
              <CompanyDefaultsForm
                key={formKey}
                company={record.data}
                companyId={company.id}
                canEdit={canEditCompany && !recordError && !record.loading}
                showBudgets={has(['budgeting'])}
                showSubscriptions={has(['subscriptions'])}
              />
            </>
          )}
        </SettingsGroup>
        <KpiRow label="Finance summary" busy={record.loading || posting.loading}>
          {posting.data || posting.error || !canViewAccounts ? (
            <StatTile
              label="Default accounts"
              value={
                posting.data ? (
                  <span dir="ltr" className="inline-block">
                    {`${formatCount(rows.length - missing)} / ${formatCount(rows.length)}`}
                  </span>
                ) : (
                  '—'
                )
              }
              hint={
                !canViewAccounts
                  ? 'No access'
                  : !posting.data
                    ? unreadableHint(posting.errorStatus)
                    : state === 'empty'
                      ? 'No posting profile yet'
                      : state === 'missing'
                        ? `${formatCount(missing)} still to set`
                        : 'All set'
              }
              tone={!posting.data ? 'neutral' : state === 'complete' ? 'good' : 'warn'}
            />
          ) : (
            <StatTileSkeleton />
          )}
          {form ? (
            <>
              <StatTile
                label="Base currency"
                value={
                  typeof record.data?.['currency'] === 'string' ? record.data['currency'] : '—'
                }
                hint={`${countOf(form.documentCurrencies.length, 'other currency', 'other currencies')} allowed`}
              />
              <StatTile
                label="Fiscal year starts"
                value={FISCAL_MONTHS[form.fiscalYearStart - 1] ?? 'January'}
                hint="New periods follow it"
              />
              <StatTile
                label="Aging columns"
                value={formatCount(form.agingBuckets.length + 2)}
                hint={agingLabels(form.agingBuckets).slice(1).join(' · ')}
              />
            </>
          ) : record.error ? null : (
            <>
              <StatTileSkeleton />
              <StatTileSkeleton />
              <StatTileSkeleton />
            </>
          )}
        </KpiRow>
      </BusinessSettingsLayout>
    </ErpPage>
  );
}
