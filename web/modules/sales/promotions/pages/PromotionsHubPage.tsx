import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  BadgePercentIcon,
  CalendarClockIcon,
  ChartPieIcon,
  CirclePauseIcon,
  FlameIcon,
  FlaskConicalIcon,
  LayersIcon,
  SparklesIcon,
  TicketIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Meter, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { NewButton } from '@erp/components/NewButton';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StudioStatBar } from '@erp/components/StudioStatBar';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import {
  endingSoon,
  mostUsed,
  promotionStatusOption,
  ruleSummary,
  scheduled,
  typeCounts,
} from '../lib/promotionsHub';
import { PROMOTION_TYPES } from '../lib/statuses';
import { LatestPromotions } from '../components/LatestPromotions';
import { PromoDay, PromoRow, rulesPath } from '../components/PromoList';
import { PromotionSimulator } from '../components/PromotionSimulator';

const SAMPLE = 200;
const STATUSES = ['draft', 'active', 'paused', 'expired', 'cancelled'] as const;
const TYPE_TONES = ['accent', 'good', 'warn', 'neutral'] as const;
const ALL = erpModulePath('promotions', 'all');

async function loadPromotions(signal: AbortSignal) {
  const [sample, ...counts] = await Promise.all([
    listEntities('Promotion', {
      sort: '-created_at',
      size: SAMPLE,
      fields: [
        'id',
        'name',
        'promotion_type',
        'status',
        'discount_value',
        'buy_quantity',
        'get_quantity',
        'starts_at',
        'ends_at',
        'current_uses',
        'max_uses',
        'applies_to',
        'requires_coupon_code',
        'coupon_code',
      ],
      signal,
    }),
    ...STATUSES.map((status) =>
      listEntities('Promotion', { filter: { status }, size: 1, fields: ['id'], signal }).then(
        (p) => p.total,
      ),
    ),
  ]);
  return {
    rows: sample.items,
    total: sample.total,
    counts: Object.fromEntries(STATUSES.map((s, i) => [s, counts[i] ?? 0])) as Record<
      (typeof STATUSES)[number],
      number
    >,
  };
}

/**
 * `/erp/promotions`: the promotions hub (linear-erp `domains/promotions`
 * dashboard): what is live, paused, or waiting to start, what ends this
 * week, what is used most and how close it is to its cap, and the mix of
 * rule types. Every promotion opens its rules and targeting.
 */
export default function PromotionsHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const today = localIsoDay();
  const horizon = addDays(today, 7);
  const [simOpen, setSimOpen] = useState(false);
  const data = useReviewResource('entity:Promotion:hub', loadPromotions);
  const rows = useMemo(() => data.data?.rows ?? [], [data.data]);
  const counts = data.data?.counts;
  const firstLoad = data.loading && !data.data;
  const failed = Boolean(data.error) && !data.data;
  const ending = useMemo(() => endingSoon(rows, today, horizon), [rows, today, horizon]);
  const upcoming = useMemo(() => scheduled(rows, today), [rows, today]);
  const used = useMemo(() => mostUsed(rows), [rows]);
  const types = useMemo(() => typeCounts(rows), [rows]);
  const totalUses = useMemo(
    () => rows.reduce((sum, row) => sum + (Number(row['current_uses']) || 0), 0),
    [rows],
  );
  const sampled = (data.data?.total ?? 0) > rows.length;
  const sampleNote = sampled
    ? `From the latest ${formatCount(rows.length)} of ${formatCount(data.data?.total ?? rows.length)} promotions.`
    : null;
  const ruleOf = (row: ErpRecord) => ruleSummary(row, (value) => formatMoney(value, currency));

  return (
    <ErpPage
      size="large"
      icon={BadgePercentIcon}
      eyebrow="Promotions"
      title="Promotions"
      description="What is live at checkout, what ends soon, and which offers customers actually use."
      actions={
        <>
          {can('sale:create') && (
            <Btn
              size="sm"
              variant="quiet"
              icon={<FlaskConicalIcon className="size-3.5" />}
              onClick={() => setSimOpen(true)}
            >
              Test promotions
            </Btn>
          )}
          <RefreshButton loading={data.loading} onClick={data.reload} updatedAt={data.updatedAt} />
          {can('promotions:create') && <NewButton noun="promotion" to={`${ALL}?new=1`} />}
        </>
      }
    >
      <ErpStack>
        {failed ? (
          <LoadFailed title="Could not load promotions." error={data.error} onRetry={data.reload} />
        ) : (
          data.error && (
            <RefreshFailed quiet what="promotions" error={data.error} onRetry={data.reload} />
          )
        )}
        {!counts ? (
          !failed && <KpiStripSkeleton count={5} />
        ) : (
          <StudioStatBar
            label="Promotion figures"
            items={[
              {
                id: 'active',
                label: 'Active',
                value: formatCount(counts.active),
                icon: SparklesIcon,
                tone: counts.active > 0 ? 'good' : 'neutral',
                to: `${ALL}?status=active`,
              },
              {
                id: 'paused',
                label: 'Paused',
                value: formatCount(counts.paused),
                icon: CirclePauseIcon,
                tone: counts.paused > 0 ? 'warn' : 'neutral',
                to: `${ALL}?status=paused`,
              },
              {
                id: 'draft',
                label: 'Drafts',
                value: formatCount(counts.draft),
                hint: upcoming.some((row) => row['status'] === 'draft')
                  ? `${formatCount(upcoming.filter((row) => row['status'] === 'draft').length)} scheduled${sampled ? ` (latest ${formatCount(rows.length)})` : ''}`
                  : undefined,
                icon: CalendarClockIcon,
                to: `${ALL}?status=draft`,
              },
              {
                id: 'ending',
                label: 'Ending 7d',
                value: formatCount(ending.length),
                hint: sampled ? `Latest ${formatCount(rows.length)}` : undefined,
                icon: FlameIcon,
                tone: ending.length > 0 ? 'warn' : 'neutral',
              },
              {
                id: 'uses',
                label: 'Times used',
                value: formatCount(totalUses),
                hint: sampled ? `Latest ${formatCount(rows.length)}` : 'All offers',
                icon: TicketIcon,
              },
            ]}
          />
        )}

        {counts && (
          <ErpSection title="By status" icon={ChartPieIcon} padded>
            <StatusMix
              label="Promotions by status"
              parts={STATUSES.map((status) => {
                const option = promotionStatusOption(status);
                return {
                  key: status,
                  label: option.label,
                  count: counts[status],
                  tone: option.tone ?? 'neutral',
                };
              })}
            />
          </ErpSection>
        )}

        {!failed && (
          <ErpColumns cols={3}>
            <ErpSection
              title="Ending this week"
              icon={FlameIcon}
              count={data.data ? ending.length : undefined}
              landmark
              bodyClassName="p-1.5"
            >
              {firstLoad ? (
                <Skeleton className="m-1.5 h-24" ariaLabel="Loading promotions ending this week" />
              ) : ending.length === 0 ? (
                <EmptyState className="py-5" icon={<FlameIcon />} title="Nothing ends this week" />
              ) : (
                <ul aria-label="Promotions ending this week" className="flex flex-col">
                  {ending.map((row) => (
                    <PromoRow
                      key={String(row.id)}
                      row={row}
                      rule={ruleOf(row)}
                      meta={
                        <>
                          ends <PromoDay value={row['ends_at']} short />
                        </>
                      }
                    />
                  ))}
                </ul>
              )}
              {sampleNote && (
                <p className={cn(chromeText.xs, 'm-0 px-1.5 pt-2 text-ink3')}>{sampleNote}</p>
              )}
            </ErpSection>

            <ErpSection
              title="Most used"
              icon={TicketIcon}
              count={data.data ? used.length : undefined}
              landmark
              bodyClassName="p-1.5"
            >
              {firstLoad ? (
                <Skeleton className="m-1.5 h-24" ariaLabel="Loading the most used promotions" />
              ) : used.length === 0 ? (
                <EmptyState
                  className="py-5"
                  icon={<TicketIcon />}
                  title="Not used yet"
                  hint="Uses count up as checkout applies a promotion."
                />
              ) : (
                <ul aria-label="Most used promotions" className="flex flex-col gap-1">
                  {used.map(({ row, uses, fill }) => (
                    <li key={String(row.id)}>
                      <Link
                        to={rulesPath(row)}
                        className={cn(
                          focusRing,
                          'flex flex-col gap-1 rounded px-1.5 py-1.5 hover:bg-panel2',
                        )}
                      >
                        <span className="flex items-baseline gap-2">
                          <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                            {String(row['name'] ?? 'Promotion')}
                          </span>
                          <span className={cn(chromeText.xs, 'erp-num shrink-0 text-ink2')}>
                            {fill === null
                              ? countOf(uses, 'use')
                              : `${formatCount(uses)} of ${formatCount(Number(row['max_uses']) || 0)}`}
                          </span>
                        </span>
                        {fill !== null && (
                          <Meter
                            value={fill}
                            max={1}
                            tone={fill >= 0.9 ? 'warn' : 'good'}
                            height={4}
                            label={`${formatPercent(fill * 100, 0)} of its uses taken`}
                          />
                        )}
                      </Link>
                    </li>
                  ))}
                </ul>
              )}
              {sampleNote && (
                <p className={cn(chromeText.xs, 'm-0 px-1.5 pt-2 text-ink3')}>{sampleNote}</p>
              )}
            </ErpSection>

            <ErpSection
              title="Rule types"
              icon={LayersIcon}
              padded
              bodyClassName="flex flex-col gap-2"
            >
              {firstLoad ? (
                <Skeleton className="h-16" ariaLabel="Loading rule types" />
              ) : (
                <StatusMix
                  label="Promotions by rule type"
                  parts={PROMOTION_TYPES.map((type, i) => ({
                    key: type.value,
                    label: type.label,
                    count: types[type.value] ?? 0,
                    tone: TYPE_TONES[i] ?? 'neutral',
                  }))}
                />
              )}
              {upcoming.length > 0 && (
                <>
                  <h3 className={cn(chromeText.xs, 'm-0 mt-1 font-medium text-ink3')}>
                    Starting soon
                  </h3>
                  <ul aria-label="Promotions starting soon" className="flex flex-col">
                    {upcoming.map((row) => (
                      <PromoRow
                        key={String(row.id)}
                        row={row}
                        rule={ruleOf(row)}
                        meta={
                          <>
                            from <PromoDay value={row['starts_at']} />
                          </>
                        }
                      />
                    ))}
                  </ul>
                </>
              )}
              {sampleNote && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{sampleNote}</p>}
            </ErpSection>
          </ErpColumns>
        )}

        {!failed && (
          <LatestPromotions
            rows={rows}
            total={data.data?.total ?? rows.length}
            loading={firstLoad}
            ruleOf={ruleOf}
            newPath={can('promotions:create') ? `${ALL}?new=1` : undefined}
          />
        )}
      </ErpStack>

      <PromotionSimulator open={simOpen} onClose={() => setSimOpen(false)} currency={currency} />
    </ErpPage>
  );
}
