import { useMemo, useState } from 'react';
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
import { Btn, chromeText, cn, EmptyState, INPUT_CLS, Notice, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, isoDayOf, localIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatPercent, showingOf } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { NewButton } from '@erp/components/NewButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed as LoadFailedPanel, NoMatches, SearchField } from '@erp/components/HubParts';
import {
  ErpColumns,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { HEADING_CONTROL } from '@erp/components/focusRescue';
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

async function loadB2b(signal: AbortSignal, includeTiers: boolean) {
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
    includeTiers
      ? collectPages(
          (page, size) =>
            listEntities('B2bTier', {
              page,
              size,
              sort: 'name',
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
          { size: 200, maxPages: 5 },
        )
      : Promise.resolve({ items: [] as readonly ErpRecord[] }),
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
  const canTiers = can('b2btier:view');
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const compact = (value: number) => formatMoney(value, currency, true);
  const today = localIsoDay();
  const [within, setWithin] = useScreenPref<Horizon>('renew:within', '90', {
    allowed: HORIZON_VALUES,
  });
  const horizon = addDays(today, Number(within));
  const data = useReviewResource(
    `entity:B2bContract:hub:${canTiers ? 'tiers' : 'no-tiers'}`,
    (signal) => loadB2b(signal, canTiers),
  );
  const [showInactive, setShowInactive] = useScreenPref<boolean>('tiers:inactive', true);
  const [renewAll, setRenewAll] = useScreenPref<boolean>('renew:all', false);
  const [query, setQuery] = useState('');
  const [tierId, setTierId] = useState('');
  const [pastOnly, setPastOnly] = useState(false);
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
  const search = query.trim().toLocaleLowerCase();
  const filtered = Boolean(search || tierId || pastOnly);
  const shownEnding = ending.filter((row) => {
    const tier = String(row['tier_id'] ?? '');
    if (tierId && (tierId === 'none' ? tier !== '' : tier !== tierId)) return false;
    if (pastOnly && (isoDayOf(row['end_date']) ?? '') >= today) return false;
    return (
      !search ||
      [row['contract_number'], names.get(String(row['customer_id'] ?? ''))].some(
        (value) => typeof value === 'string' && value.toLocaleLowerCase().includes(search),
      )
    );
  });
  const soonCount = buckets
    .filter((b) => b.key === 'past' || b.key === '30')
    .reduce((sum, b) => sum + b.count, 0);
  const activeTiers = tiers.filter((t) => t.active);
  const deepest = activeTiers.reduce((max, t) => Math.max(max, t.discount), 0);
  const sampled = (data.data?.activeTotal ?? 0) > contracts.length;
  const drafts = data.data?.drafts ?? 0;
  const list = erpModulePath('b2b', 'contracts');
  const tiersPath = erpModulePath('b2b', 'tiers');
  const mayCreate = can('b2bcontract:create');
  const createPath = `${list}?new=1`;

  return (
    <ErpPage
      size="large"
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
                {canTiers && (
                  <StatTile
                    label="Tiers"
                    value={formatCount(activeTiers.length)}
                    hint={activeTiers.length ? `Up to ${formatPercent(deepest, 2)} off` : undefined}
                    icon={LayersIcon}
                    to={tiersPath}
                  />
                )}
              </KpiStrip>
            )}

            {sampled && (
              <Notice
                compact
                title={`Showing the latest ${formatCount(contracts.length)} active contracts`}
                description="Renewals, values and tier totals use this sample."
                actions={
                  <ButtonLink to={`${list}?status=active`} variant="quiet">
                    View all active contracts
                  </ButtonLink>
                }
              />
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
                count={data.data ? shownEnding.length : undefined}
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
                  {(ending.length > 0 || filtered) && (
                    <ErpToolbar
                      label="Renewal filters"
                      start={
                        <>
                          <SearchField
                            label="Search renewals"
                            placeholder="Customer or contract"
                            value={query}
                            onChange={setQuery}
                            onClear={() => setQuery('')}
                            slashFocus
                            className="w-52 max-w-full"
                          />
                          <select
                            aria-label="Renewal tier"
                            className={cn(INPUT_CLS, 'w-auto max-w-full')}
                            value={tierId}
                            onChange={(event) => setTierId(event.target.value)}
                          >
                            <option value="">All tiers</option>
                            <option value="none">No tier</option>
                            {tiers.map((tier) => (
                              <option key={tier.id} value={tier.id}>
                                {tier.name}
                              </option>
                            ))}
                          </select>
                          <ErpSwitch
                            label="Past end date only"
                            checked={pastOnly}
                            onChange={setPastOnly}
                          />
                        </>
                      }
                    />
                  )}
                  {!data.data ? (
                    <Skeleton className="m-1.5 h-24" />
                  ) : filtered && shownEnding.length === 0 ? (
                    <NoMatches
                      bare
                      title="No matching contracts"
                      onClear={() => {
                        setQuery('');
                        setTierId('');
                        setPastOnly(false);
                      }}
                    />
                  ) : ending.length === 0 && within !== '180' ? (
                    <NoMatches
                      bare
                      icon={<AlarmClockIcon />}
                      title={`No terms end in the next ${within} days`}
                      hint=""
                      clearLabel="Look 180 days ahead"
                      focusAfterClear={HEADING_CONTROL}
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
                        rows={renewAll ? shownEnding : shownEnding.slice(0, RENEW_PREVIEW)}
                        names={names}
                        today={today}
                        currency={currency}
                      />
                      {shownEnding.length > RENEW_PREVIEW && (
                        <div className="mt-1 flex flex-wrap items-center gap-2 px-1.5">
                          <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                            {showingOf(
                              renewAll ? shownEnding.length : RENEW_PREVIEW,
                              shownEnding.length,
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
                            {renewAll
                              ? 'Show fewer'
                              : `Show all ${formatCount(shownEnding.length)}`}
                          </Btn>
                        </div>
                      )}
                    </>
                  )}
                </div>
              </ErpSection>

              {canTiers && (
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
              )}
            </ErpColumns>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
