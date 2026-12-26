import { useMemo } from 'react';
import {
  AlarmClockIcon,
  BarChart3Icon,
  Building2Icon,
  CalendarRangeIcon,
  FileSignatureIcon,
  LayersIcon,
  PlusIcon,
  Table2Icon,
  WalletIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, localIsoDay } from '@erp/kit/days';
import type { ErpEntityField } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatPercent, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { NewButton } from '@erp/components/NewButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed as LoadFailedPanel, NoMatches } from '@erp/components/HubParts';
import {
  ErpColumns,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { KpiStrip, KpiStripSkeleton, LoadFailed, SeeAll } from '@erp/components/CommerceBlocks';
import {
  activeValue,
  endingByMonth,
  endingContracts,
  expiryBuckets,
  otherCurrencyContracts,
  tierSummary,
} from '../lib/b2bHub';
import {
  EndingByMonth,
  EndingByMonthTable,
  ExpiryBuckets,
  RenewList,
  TierTable,
} from '../components/B2bHubParts';

const SAMPLE = 200;
const RENEW_PREVIEW = 10;
const CUSTOMER_REF: readonly ErpEntityField[] = [
  { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' },
];

type Horizon = '30' | '90' | '180';
const HORIZONS: readonly { readonly value: Horizon; readonly label: string }[] = [
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '180', label: '180 days' },
];
const HORIZON_VALUES = HORIZONS.map((h) => h.value);

type TermsView = 'bars' | 'table';
const TERMS_VIEWS: readonly ViewToggleOption<TermsView>[] = [
  { value: 'bars', label: 'Bars by month', icon: BarChart3Icon },
  { value: 'table', label: 'Table by month', icon: Table2Icon },
];
const TERMS_MODES = TERMS_VIEWS.map((v) => v.value);

async function loadB2b(signal: AbortSignal) {
  const [active, drafts, tiers] = await Promise.all([
    listEntities('B2bContract', {
      filter: { status: 'active' },
      sort: '-created_at',
      size: SAMPLE,
      fields: [
        'id',
        'contract_number',
        'customer_id',
        'tier_id',
        'start_date',
        'end_date',
        'contract_value',
        'currency',
        'status',
      ],
      signal,
    }),
    listEntities('B2bContract', { filter: { status: 'draft' }, size: 1, fields: ['id'], signal }),
    listEntities('B2bTier', {
      sort: 'name',
      size: 50,
      fields: [
        'id',
        'tier_code',
        'name',
        'discount_percent',
        'min_order_amount',
        'currency',
        'status',
      ],
      signal,
    }),
  ]);
  return {
    contracts: active.items,
    activeTotal: active.total,
    drafts: drafts.total,
    tiers: tiers.items,
  };
}

/**
 * `/erp/b2b`: trade customers (linear-erp `registerB2bDashboard`): active
 * contracts and their value, when each term ends over the next twelve
 * months, which contracts need renewing now, and each tier's pricing with
 * the contracts on it.
 */
export default function B2bHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const compact = (value: number) => formatMoney(value, currency, true);
  const today = localIsoDay();
  const [within, setWithin] = useScreenPref<Horizon>('renew:within', '90', {
    allowed: HORIZON_VALUES,
  });
  const horizon = addDays(today, Number(within));
  const data = useErpResource('entity:B2bContract:hub', loadB2b);
  const [showInactive, setShowInactive] = useScreenPref<boolean>('tiers:inactive', true);
  const [renewAll, setRenewAll] = useScreenPref<boolean>('renew:all', false);
  const [termsView, setTermsView] = useViewMode<TermsView>(TERMS_MODES, 'bars', 'terms');
  const contracts = useMemo(() => data.data?.contracts ?? [], [data.data]);
  const buckets = useMemo(
    () => expiryBuckets(contracts, today, currency),
    [contracts, today, currency],
  );
  const months = useMemo(
    () => endingByMonth(contracts, today, 12, currency),
    [contracts, today, currency],
  );
  const ending = useMemo(() => endingContracts(contracts, horizon), [contracts, horizon]);
  const value = useMemo(() => activeValue(contracts, currency), [contracts, currency]);
  const otherCurrency = useMemo(
    () => otherCurrencyContracts(contracts, currency),
    [contracts, currency],
  );
  const tiers = useMemo(
    () => tierSummary(data.data?.tiers ?? [], contracts, currency),
    [data.data, contracts, currency],
  );
  const shownTiers = useMemo(
    () => (showInactive ? tiers : tiers.filter((t) => t.active)),
    [tiers, showInactive],
  );
  const names = useRefLabels(CUSTOMER_REF, ending);
  const soonCount = buckets
    .filter((b) => b.key === 'past' || b.key === '30')
    .reduce((sum, b) => sum + b.count, 0);
  const deepest = tiers.reduce((max, t) => Math.max(max, t.discount), 0);
  const sampled = (data.data?.activeTotal ?? 0) > contracts.length;
  const drafts = data.data?.drafts ?? 0;
  const list = erpModulePath('b2b', 'contracts');
  const tiersPath = erpModulePath('b2b', 'tiers');
  const mayCreate = can('b2bcontract:create');
  const createPath = `${list}?new=1`;

  return (
    <ErpPage
      size="default"
      icon={Building2Icon}
      eyebrow="B2B"
      title="Trade customers"
      description="Active contracts, when their terms end, and the tier pricing behind them."
      actions={
        <>
          <RefreshButton loading={data.loading} onClick={data.reload} updatedAt={data.updatedAt} />
          {mayCreate && <NewButton noun="contract" to={createPath} />}
        </>
      }
    >
      <ErpStack>
        {data.error && data.data && (
          <LoadFailed quiet what="B2B contracts" error={data.error} onRetry={data.reload} />
        )}
        {data.error && !data.data ? (
          <LoadFailedPanel
            title="Could not load B2B contracts."
            error={data.error}
            onRetry={data.reload}
          />
        ) : (
          <>
            {!data.data ? (
              <KpiStripSkeleton count={4} />
            ) : (
              <KpiStrip label="B2B figures" busy={data.loading}>
                <StatTile
                  label="Active contracts"
                  value={formatCount(data.data.activeTotal)}
                  hint={countOf(drafts, 'draft')}
                  icon={FileSignatureIcon}
                  to={`${list}?status=active`}
                />
                <StatTile
                  label="Contract value"
                  value={money(value)}
                  hint={
                    otherCurrency > 0
                      ? `Leaves out ${countOf(otherCurrency, 'contract')} in other currencies`
                      : sampled
                        ? `Latest ${SAMPLE} active contracts`
                        : 'Across active contracts'
                  }
                  icon={WalletIcon}
                  tone="good"
                />
                <StatTile
                  label="To renew now"
                  value={formatCount(soonCount)}
                  hint="Ended, or ending within 30 days"
                  icon={AlarmClockIcon}
                  tone={soonCount > 0 ? 'warn' : 'neutral'}
                />
                <StatTile
                  label="Tiers"
                  value={formatCount(tiers.filter((t) => t.active).length)}
                  hint={tiers.length ? `Up to ${formatPercent(deepest, 2)} off` : undefined}
                  icon={LayersIcon}
                  to={tiersPath}
                />
              </KpiStrip>
            )}

            <ErpSection
              title="Terms ending, next 12 months"
              icon={CalendarRangeIcon}
              landmark
              padded
              resetKeys={[termsView]}
              actions={
                <ViewToggle
                  label="Terms layout"
                  options={TERMS_VIEWS}
                  value={termsView}
                  onChange={setTermsView}
                />
              }
            >
              {!data.data ? (
                <Skeleton className="h-32 w-full" />
              ) : contracts.length === 0 ? (
                <EmptyState
                  className="py-5"
                  icon={<FileSignatureIcon />}
                  title="No active contracts"
                  hint="A contract counts here once it is activated."
                  action={
                    drafts > 0 ? (
                      <ButtonLink to={`${list}?status=draft`}>
                        {`Review ${countOf(drafts, 'draft')}`}
                      </ButtonLink>
                    ) : mayCreate ? (
                      <NewButton noun="contract" to={createPath} shortcut={false} />
                    ) : undefined
                  }
                />
              ) : (
                <ErpStack tight>
                  {termsView === 'table' ? (
                    <EndingByMonthTable months={months} money={money} />
                  ) : (
                    <EndingByMonth months={months} money={money} compact={compact} />
                  )}
                  <ExpiryBuckets buckets={buckets} compact={compact} />
                </ErpStack>
              )}
            </ErpSection>

            <ErpColumns>
              <ErpSection
                title="Renew next"
                icon={AlarmClockIcon}
                landmark
                resetKeys={[within, renewAll]}
                count={data.data ? ending.length : undefined}
                description={`Active contracts past their end date or ending within ${within} days.`}
                actions={
                  <>
                    <Segments<Horizon>
                      label="Renew within"
                      value={within}
                      onChange={setWithin}
                      options={HORIZONS}
                    />
                    <SeeAll to={`${list}?status=active`}>Active contracts</SeeAll>
                  </>
                }
              >
                <div className="p-1.5">
                  {!data.data ? (
                    <Skeleton className="m-1.5 h-24" />
                  ) : ending.length === 0 && within !== '180' ? (
                    <NoMatches
                      bare
                      icon={<AlarmClockIcon />}
                      title={`No terms end in the next ${within} days`}
                      hint=""
                      clearLabel="Look 180 days ahead"
                      onClear={() => setWithin('180')}
                    />
                  ) : ending.length === 0 ? (
                    <EmptyState
                      className="py-5"
                      icon={<AlarmClockIcon />}
                      title={`No terms end in the next ${within} days`}
                    />
                  ) : (
                    <>
                      <RenewList
                        rows={renewAll ? ending : ending.slice(0, RENEW_PREVIEW)}
                        names={names}
                        today={today}
                        currency={currency}
                      />
                      {ending.length > RENEW_PREVIEW && (
                        <div className="mt-1 flex flex-wrap items-center gap-2 px-1.5">
                          <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                            {showingOf(
                              renewAll ? ending.length : RENEW_PREVIEW,
                              ending.length,
                              'contract',
                            )}
                          </span>
                          <Btn
                            size="xs"
                            variant="quiet"
                            data-print="hide"
                            aria-expanded={renewAll}
                            onClick={() => setRenewAll(!renewAll)}
                          >
                            {renewAll ? 'Show fewer' : `Show all ${formatCount(ending.length)}`}
                          </Btn>
                        </div>
                      )}
                    </>
                  )}
                </div>
              </ErpSection>

              <ErpSection
                title="Tier pricing"
                icon={LayersIcon}
                landmark
                resetKeys={[showInactive]}
                count={data.data ? shownTiers.length : undefined}
                description="Each tier’s discount and minimum order, with the active contracts on it."
                actions={
                  <>
                    <ErpSwitch
                      label="Inactive tiers"
                      checked={showInactive}
                      onChange={setShowInactive}
                    />
                    <SeeAll to={tiersPath}>Tiers</SeeAll>
                  </>
                }
              >
                {!data.data ? (
                  <Skeleton className="m-3 h-24" />
                ) : tiers.length === 0 ? (
                  <EmptyState
                    className="py-5"
                    icon={<LayersIcon />}
                    title="No B2B tiers"
                    hint="A tier sets a trade customer’s discount and minimum order."
                    action={
                      can('b2btier:create') ? (
                        <ButtonLink
                          to={`${tiersPath}?new=1`}
                          icon={<PlusIcon className="size-3.5" />}
                        >
                          New tier
                        </ButtonLink>
                      ) : undefined
                    }
                  />
                ) : shownTiers.length === 0 ? (
                  <NoMatches
                    bare
                    icon={<LayersIcon />}
                    title="No active B2B tiers"
                    hint="Turn on inactive tiers to see the rest."
                    clearLabel="Show inactive tiers"
                    onClear={() => setShowInactive(true)}
                  />
                ) : (
                  <TierTable tiers={shownTiers} money={money} compact={compact} />
                )}
              </ErpSection>
            </ErpColumns>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
