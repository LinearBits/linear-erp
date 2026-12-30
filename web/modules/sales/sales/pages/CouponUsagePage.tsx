import { useCallback, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  BadgePercentIcon,
  GaugeIcon,
  LineChartIcon,
  PlusIcon,
  SparklesIcon,
  TicketIcon,
  WalletIcon,
} from 'lucide-react';
import { EmptyState, EmptyStatePresentational, INPUT_CLS, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatMoney, showingOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatTile } from '@erp/components/charts/StatParts';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import {
  LoadFailed as SectionLoadFailed,
  noMatchesEmpty,
  SearchField,
} from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { KpiStrip, KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import {
  COUPON_STATE,
  countStates,
  couponUsage,
  discountRule,
  redemptionsByCoupon,
  redemptionsPerDay,
  type CouponState,
} from '../lib/coupons';
import { text } from '../lib/documents';
import {
  loadCoupons,
  loadRedemptions,
  REDEMPTION_PAGE,
  REDEMPTION_PAGES,
} from '../lib/couponsLoad';
import { FootNote, HeaderNote } from '../components/layout';
import { BatchCodesSheet } from '../components/BatchCodesSheet';
import {
  couponColumns,
  sortCouponRows,
  usedLabel,
  type CouponRow,
} from '../components/CouponColumns';

type Span = '7' | '30' | '90';
const SPAN_VALUES: readonly Span[] = ['7', '30', '90'];
const SPANS: readonly { value: Span; label: string }[] = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
];
type Show = 'all' | CouponState;
const STATES = Object.keys(COUPON_STATE) as CouponState[];
const SHOW_VALUES: readonly Show[] = ['all', ...STATES];
const ATTENTION = ['all', 'expiring', 'limit'] as const;
type Attention = (typeof ATTENTION)[number];

/**
 * `/erp/sales/coupon-usage`: coupons by use (linear-erp `CouponsContent`
 * stats): which codes are live, how close each is to its limit, redemptions
 * and discount given over a window, and a batch code maker.
 */
export default function CouponUsagePage() {
  const can = useErpCan();
  const navigate = useNavigate();
  const currency = useErpCurrency();
  const money = useCallback((value: number) => formatMoney(value, currency), [currency]);
  const [span, setSpan] = useQueryParam<Span>('window', '30', { allowed: SPAN_VALUES });
  const [show, setShow] = useQueryParam<Show>('show', 'all', { allowed: SHOW_VALUES });
  const [query, setQuery] = useQueryText('q');
  const [attention, setAttention] = useQueryParam<Attention>('attention', 'all', {
    allowed: ATTENTION,
  });
  const [metric, setMetric] = useQueryParam<'count' | 'discount'>('metric', 'count', {
    allowed: ['count', 'discount'],
  });
  const [onlyRedeemed, setOnlyRedeemed] = useScreenPref<boolean>('onlyRedeemed', false);
  const [sort, setSort] = useQueryParam('sort', '');
  const [batchOpen, setBatchOpen] = useState(false);
  const today = localIsoDay();
  const from = addDays(today, -(Number(span) - 1));
  const windowLabel = dayRangeLabel(from, today);

  const coupons = useErpResource('entity:Coupon:sales-usage', loadCoupons);
  const redemptions = useErpResource(`entity:CouponRedemption:sales-usage:${from}`, (signal) =>
    loadRedemptions(from, signal),
  );
  const perCoupon = useMemo(
    () => redemptionsByCoupon(redemptions.data?.rows ?? [], { from, to: today }),
    [redemptions.data, from, today],
  );
  const trend = useMemo(
    () => redemptionsPerDay(redemptions.data?.rows ?? [], from, today),
    [redemptions.data, from, today],
  );
  const rows: readonly CouponRow[] = useMemo(
    () =>
      (coupons.data?.items ?? [])
        .map((record) => {
          const inWindow = perCoupon.get(String(record.id ?? ''));
          return {
            record,
            usage: couponUsage(record, today),
            redeemed: inWindow?.count ?? 0,
            discount: inWindow?.discount ?? 0,
          };
        })
        .sort((a, b) => b.redeemed - a.redeemed || b.usage.uses - a.usage.uses),
    [coupons.data, perCoupon, today],
  );
  const byState = useMemo(() => countStates(rows.map((row) => row.usage.state)), [rows]);
  const available = redemptions.data !== undefined;
  const term = query.trim().toLowerCase();
  const nearLimit = (row: CouponRow) => row.usage.state === 'live' && (row.usage.fill ?? 0) >= 0.8;
  const pool = rows.filter(
    (row) =>
      (!available || !onlyRedeemed || row.redeemed > 0) &&
      (!term ||
        [row.record['code'], row.record['name']].some((value) =>
          text(value).toLowerCase().includes(term),
        )) &&
      (attention !== 'expiring' || row.usage.expiring) &&
      (attention !== 'limit' || nearLimit(row)),
  );
  const poolByState = countStates(pool.map((row) => row.usage.state));
  const shown = sortCouponRows(
    show === 'all' ? pool : pool.filter((row) => row.usage.state === show),
    sort,
  );
  const shownTotals = shown.reduce(
    (sum, row) => ({
      redeemed: sum.redeemed + row.redeemed,
      discount: sum.discount + row.discount,
    }),
    { redeemed: 0, discount: 0 },
  );
  const firstVisit = coupons.data !== undefined && rows.length === 0 && !coupons.error;
  const clearFilters = () => {
    setShow(null, { resets: ['attention'] });
    setQuery('');
    setOnlyRedeemed(false);
  };
  const openCoupon = (row: CouponRow) =>
    void navigate(
      `${erpModulePath('sales', 'coupons')}?record=${encodeURIComponent(String(row.record.id ?? ''))}`,
    );
  const cursor = useListCursor(shown, (row) => String(row.record.id ?? ''), {
    onOpen: openCoupon,
  });
  const nearCap = rows.filter(nearLimit).length;
  const redeemedTotal = trend.reduce((sum, p) => sum + p.count, 0);
  const discountTotal = trend.reduce((sum, p) => sum + p.value, 0);
  const mayCreate = can('coupons:create');
  const taken = useMemo(
    () => new Set((coupons.data?.items ?? []).map((c) => text(c['code']).toUpperCase())),
    [coupons.data],
  );
  const redeemedHeader = `Redeemed, ${span} days`;

  const columns = useMemo(
    () => couponColumns(money, redeemedHeader, available),
    [money, redeemedHeader, available],
  );

  return (
    <ErpPage
      size="default"
      icon={BadgePercentIcon}
      eyebrow="Sales"
      title="Coupon usage"
      description="Which codes are live, how close each is to its limit, and how often customers redeem them."
      actions={
        <>
          <Segments<Span>
            label="Window"
            value={span}
            onChange={(next) => setSpan(next, { push: true })}
            options={SPANS}
          />
          <RefreshButton
            loading={coupons.loading || redemptions.loading}
            onClick={() => {
              coupons.reload();
              redemptions.reload();
            }}
            updatedAt={[coupons.updatedAt, redemptions.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        {coupons.error && (
          <LoadFailed
            what="coupons"
            error={coupons.error}
            onRetry={coupons.reload}
            quiet={coupons.data !== undefined}
          />
        )}
        {redemptions.error && (
          <LoadFailed
            what="redemptions"
            error={redemptions.error}
            onRetry={redemptions.reload}
            quiet={redemptions.data !== undefined}
          />
        )}
        {!coupons.data && !coupons.error ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <KpiStrip label="Coupon figures" busy={coupons.loading || redemptions.loading}>
            <StatTile
              label="Live codes"
              value={coupons.data ? formatCount(byState.live) : '—'}
              hint={
                coupons.data
                  ? `${formatCount(byState.scheduled)} ${byState.scheduled === 1 ? 'starts' : 'start'} later`
                  : 'Codes unavailable'
              }
              icon={SparklesIcon}
              tone="good"
            />
            <StatTile
              label="Redemptions"
              value={available ? formatCount(redeemedTotal) : '—'}
              hint={windowLabel}
              icon={TicketIcon}
              spark={available && trend.length > 1 ? trend.map((p) => p.count) : undefined}
            />
            <StatTile
              label="Discount given"
              value={available ? money(discountTotal) : '—'}
              hint={windowLabel}
              icon={WalletIcon}
            />
            <StatTile
              label="Near their limit"
              value={coupons.data ? formatCount(nearCap) : '—'}
              hint="Live codes 80% used or more"
              icon={GaugeIcon}
              tone={nearCap > 0 ? 'warn' : 'neutral'}
            />
          </KpiStrip>
        )}

        <ErpSection
          title={metric === 'count' ? 'Redemptions per day' : 'Discount per day'}
          icon={LineChartIcon}
          actions={
            <>
              <HeaderNote>{windowLabel}</HeaderNote>
              <Segments<'count' | 'discount'>
                label="Trend metric"
                value={metric}
                onChange={setMetric}
                options={[
                  { value: 'count', label: 'Redemptions' },
                  { value: 'discount', label: 'Discount' },
                ]}
              />
            </>
          }
          padded
          landmark
          resetKeys={[span]}
        >
          {redemptions.error && !redemptions.data ? (
            <SectionLoadFailed
              title="Redemptions did not load"
              onRetry={redemptions.reload}
              bare
              quiet
            />
          ) : redemptions.loading && !redemptions.data ? (
            <Skeleton className="h-40 w-full" />
          ) : redeemedTotal > 0 ? (
            <TrendChart
              points={metric === 'count' ? trend.map((p) => ({ ...p, value: p.count })) : trend}
              title={`Coupon ${metric === 'count' ? 'redemptions' : 'discount'} per day, ${windowLabel}`}
              description={`${countOf(redeemedTotal, 'redemption')}, ${money(discountTotal)} off in all.`}
              valueLabel={metric === 'count' ? 'Redemptions' : 'Discount'}
              formatValue={metric === 'count' ? (v) => `${formatCount(v)} redeemed` : money}
              formatAxis={metric === 'count' ? (v) => formatCount(v) : money}
            />
          ) : (
            <EmptyState
              className="py-6"
              icon={<TicketIcon />}
              title="No coupons redeemed in this window"
              hint="A redemption is counted when checkout takes a code."
            />
          )}
          {redemptions.data?.capped && (
            <FootNote className="mt-2">
              {`Counted from the latest ${formatCount(REDEMPTION_PAGE * REDEMPTION_PAGES)} redemptions.`}
            </FootNote>
          )}
        </ErpSection>

        <ErpStack tight>
          <ErpToolbar
            label="Coupon list"
            sticky
            print="params"
            start={
              <>
                <SearchField
                  label="Find a coupon by code or name"
                  value={query}
                  onChange={setQuery}
                  className="w-full max-w-xs"
                  slashFocus
                />
                <select
                  className={INPUT_CLS}
                  aria-label="Coupon attention"
                  value={attention}
                  onChange={(event) => setAttention(event.target.value as Attention)}
                >
                  <option value="all">All limits and dates</option>
                  <option value="expiring">Expires within 7 days</option>
                  <option value="limit">Near limit (80% used)</option>
                </select>
                <Segments<Show>
                  label="Show"
                  value={show}
                  onChange={(next) => setShow(next, { push: true })}
                  options={[
                    { value: 'all', label: 'All', count: pool.length },
                    ...STATES.map((state) => ({
                      value: state,
                      label: COUPON_STATE[state].label,
                      count: poolByState[state],
                      tone: COUPON_STATE[state].tone,
                    })),
                  ]}
                />
                {(coupons.data?.total ?? 0) > rows.length && (
                  <HeaderNote>
                    {`${showingOf(rows.length, coupons.data?.total ?? 0, 'code')}, the first by code.`}
                  </HeaderNote>
                )}
              </>
            }
            end={
              <>
                {available && (
                  <ErpSwitch
                    label="Only codes redeemed"
                    checked={onlyRedeemed}
                    onChange={setOnlyRedeemed}
                  />
                )}
                <ReportCsvButton
                  title="Coupon usage"
                  header={[
                    'Code',
                    'Name',
                    'Discount',
                    'Used',
                    redeemedHeader,
                    'Discount given',
                    'State',
                  ]}
                  rows={() =>
                    shown.map((row) => [
                      text(row.record['code']),
                      text(row.record['name']),
                      discountRule(row.record, money),
                      usedLabel(row.usage),
                      available ? row.redeemed : '',
                      available ? row.discount : '',
                      COUPON_STATE[row.usage.state].label,
                    ])
                  }
                  disabled={shown.length === 0}
                />
                {mayCreate && <NewButton label="Batch codes" onClick={() => setBatchOpen(true)} />}
              </>
            }
          />
          {coupons.error && !coupons.data ? (
            <SectionLoadFailed title="Could not load coupons." onRetry={coupons.reload} quiet />
          ) : firstVisit ? (
            <FirstVisitOrArchived
              entity="Coupon"
              scope="sales-usage"
              plural="coupons"
              icon={BadgePercentIcon}
              listPath={erpModulePath('sales', 'coupons')}
              action={
                mayCreate && (
                  <ButtonLink
                    to={`${erpModulePath('sales', 'coupons')}?new=1`}
                    icon={<PlusIcon className="size-3.5" />}
                  >
                    New coupon
                  </ButtonLink>
                )
              }
            >
              <EmptyStatePresentational
                icon={BadgePercentIcon}
                title={mayCreate ? 'Add your first coupon' : 'No coupons yet'}
                description={
                  mayCreate
                    ? 'Add one coupon or make a batch of codes, then see how often customers redeem each one.'
                    : 'Codes show here with how often customers redeem them.'
                }
              >
                {mayCreate && (
                  <ButtonLink
                    to={`${erpModulePath('sales', 'coupons')}?new=1`}
                    icon={<PlusIcon className="size-3.5" />}
                  >
                    New coupon
                  </ButtonLink>
                )}
              </EmptyStatePresentational>
            </FirstVisitOrArchived>
          ) : (
            <DataTable
              label="Coupons by use"
              columns={columns}
              rows={shown}
              rowKey={(row, i) => String(row.record.id ?? i)}
              loading={coupons.loading && !coupons.data}
              failed={coupons.error !== null}
              sort={sort || undefined}
              onSort={(next) => setSort(next ?? null)}
              activeKey={cursor.activeKey}
              onRowActivate={openCoupon}
              footer={
                shown.length > 1 ? (
                  <tr>
                    <th scope="row" colSpan={3} className="text-start font-medium">
                      {countOf(shown.length, 'code')}
                    </th>
                    <td className="erp-num">
                      {available ? formatCount(shownTotals.redeemed) : '—'}
                    </td>
                    <td className="erp-num">{available ? money(shownTotals.discount) : '—'}</td>
                    <td />
                  </tr>
                ) : undefined
              }
              empty={noMatchesEmpty({
                onClear: clearFilters,
                icon: <BadgePercentIcon />,
                ...(term || attention !== 'all'
                  ? {
                      title: 'No matching coupons',
                      hint: 'Try another code, name or filter.',
                    }
                  : show === 'all'
                    ? {
                        title: 'No codes redeemed in this window',
                        hint: 'A redemption is counted when checkout takes a code.',
                      }
                    : {
                        title: 'No coupons in this state',
                        hint: 'Pick another state, or clear the filters to see every code.',
                      }),
              })}
            />
          )}
        </ErpStack>
      </ErpStack>
      <BatchCodesSheet open={batchOpen} onClose={() => setBatchOpen(false)} taken={taken} />
    </ErpPage>
  );
}
