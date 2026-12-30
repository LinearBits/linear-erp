import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  HeartHandshakeIcon,
  PieChartIcon,
  RepeatIcon,
  SparklesIcon,
  UserRoundXIcon,
  UsersIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayLongLabel, isIsoDay } from '@erp/kit/days';
import { formatCount, formatMoney, countOf, formatPercent } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import {
  concentrationNote,
  daysAgo,
  overdueLabel,
  profilePath,
  rhythmLabel,
  RISK,
  segmentCopy,
  WINDOW_CHOICES,
  WINDOW_LABELS,
  type CustomerInsights,
  type CustomerScore,
  type SegmentSummary,
  type WindowChoice,
} from '../lib/insights';

const scoreKey = (score: CustomerScore) => score.customer_id;
const segmentKey = (segment: SegmentSummary) => segment.segment;

function CustomerCell({ score }: { readonly score: CustomerScore }) {
  const displayName = score.name.trim() || 'Unnamed customer';
  return (
    <span className="flex min-w-0 flex-col">
      <Link
        to={profilePath(score.customer_id)}
        className={cn('truncate text-ink underline-offset-2 hover:underline', focusRing)}
      >
        {displayName}
      </Link>
      {(score.email || score.phone) && (
        <span className={cn(chromeText.xs, 'truncate text-ink3')}>
          {score.email && <a href={`mailto:${score.email}`}>{score.email}</a>}
          {score.email && score.phone && ' · '}
          {score.phone && <a href={`tel:${score.phone.replace(/\s/g, '')}`}>{score.phone}</a>}
        </span>
      )}
    </span>
  );
}

/**
 * The customer base scored on how recently, how often and how much each
 * customer bought (`getCustomerInsights`): who the best customers are, who is
 * slipping away by their own buying rhythm, and how much of the takings rests
 * on how few.
 */
export default function CustomerInsightsPage() {
  const [query, setQuery] = useState('');
  const [channel, setChannel] = useState<'all' | 'phone' | 'email'>('all');
  const [priority, setPriority] = useState<'spent' | 'late'>('spent');
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const [windowDays, setWindowDays] = useScreenPref<WindowChoice>('insightWindow', '365', {
    allowed: WINDOW_CHOICES,
  });
  const resource = useErpResource(`entity:Customer:insights:${windowDays}`, (signal) =>
    callErpFunction<CustomerInsights>('getCustomerInsights', { days: Number(windowDays) }, signal),
  );
  const insights = resource.data;
  const summary = insights?.summary;
  const segments = useMemo(() => summary?.segments ?? [], [summary]);
  const matches = matchTerms(query);
  const matchesCustomer = (s: CustomerScore) =>
    (channel === 'all' || Boolean(s[channel]?.trim())) &&
    matches(s.name.trim() || 'Unnamed customer', s.phone, s.email, segmentCopy(s.segment).label);
  const winBack = insights?.win_back.filter(matchesCustomer) ?? [];
  if (priority === 'late') winBack.sort((a, b) => b.overdue_ratio - a.overdue_ratio);
  const best = insights?.best.filter(matchesCustomer) ?? [];
  const clear = () => {
    setQuery('');
    setChannel('all');
  };
  const filtered = query.trim() || channel !== 'all';
  const noMatch = noMatchesEmpty({
    query: query.trim() || (channel === 'email' ? 'Has email' : 'Has phone'),
    hint:
      channel === 'all'
        ? 'Try a different name, phone, email or segment.'
        : 'Try another contact method or clear the filters.',
    onClear: clear,
  });

  const segmentColumns: readonly DataTableColumn<SegmentSummary>[] = [
    {
      key: 'segment',
      header: 'Segment',
      render: (s) => {
        const copy = segmentCopy(s.segment);
        return (
          <span className="flex min-w-0 flex-col gap-0.5">
            <Chip tone={copy.tone} icon={null}>
              {copy.label}
            </Chip>
            <span className={cn(chromeText.xs, 'whitespace-normal text-ink3')}>{copy.hint}</span>
          </span>
        );
      },
    },
    {
      key: 'customers',
      header: 'Customers',
      align: 'right',
      render: (s) => <span className="erp-num">{formatCount(s.customers)}</span>,
    },
    {
      key: 'spent',
      header: 'Spent',
      align: 'right',
      render: (s) => <span className="erp-num">{money(s.spent)}</span>,
    },
    {
      key: 'share',
      header: 'Of takings',
      align: 'right',
      render: (s) => <span className="erp-num">{formatPercent(s.share)}</span>,
    },
  ];

  const winBackColumns: readonly DataTableColumn<CustomerScore>[] = [
    { key: 'customer', header: 'Customer', render: (s) => <CustomerCell score={s} /> },
    {
      key: 'risk',
      header: 'Standing',
      render: (s) => (
        <Chip tone={RISK[s.churn_risk].tone} icon={null}>
          {RISK[s.churn_risk].label}
        </Chip>
      ),
    },
    {
      key: 'last',
      header: 'Last bought',
      render: (s) => (
        <span className="flex flex-col">
          <span>{daysAgo(s.recency_days)}</span>
          <span className={cn(chromeText.xs, 'text-ink3')}>
            Buys {rhythmLabel(s.usual_gap_days)}
          </span>
        </span>
      ),
    },
    {
      key: 'overdue',
      header: 'How late',
      render: (s) => (
        <span className="flex flex-col">
          {overdueLabel(s)}
          {isIsoDay(s.expected_next) && (
            <span className={cn(chromeText.xs, 'text-ink3')}>
              Expected {dayLongLabel(s.expected_next)}
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'orders',
      header: 'Orders',
      align: 'right',
      render: (s) => <span className="erp-num">{formatCount(s.orders)}</span>,
    },
    {
      key: 'spent',
      header: 'Spent',
      align: 'right',
      render: (s) => <span className="erp-num font-semibold text-ink">{money(s.spent)}</span>,
    },
  ];

  const bestColumns: readonly DataTableColumn<CustomerScore>[] = [
    { key: 'customer', header: 'Customer', render: (s) => <CustomerCell score={s} /> },
    {
      key: 'segment',
      header: 'Segment',
      render: (s) => {
        const copy = segmentCopy(s.segment);
        return (
          <Chip tone={copy.tone} icon={null}>
            {copy.label}
          </Chip>
        );
      },
    },
    { key: 'last', header: 'Last bought', render: (s) => dayLongLabel(s.last_order) },
    {
      key: 'orders',
      header: 'Orders',
      align: 'right',
      render: (s) => <span className="erp-num">{formatCount(s.orders)}</span>,
    },
    {
      key: 'average',
      header: 'Average order',
      align: 'right',
      render: (s) => <span className="erp-num">{money(s.average_order)}</span>,
    },
    {
      key: 'spent',
      header: 'Spent',
      align: 'right',
      render: (s) => <span className="erp-num font-semibold text-ink">{money(s.spent)}</span>,
    },
  ];

  return (
    <ErpPage
      size="large"
      icon={SparklesIcon}
      eyebrow="Customers"
      title="Customer insights"
      description="Who your best customers are, and who is slipping away."
      actions={
        <RefreshButton
          loading={resource.loading}
          onClick={resource.reload}
          updatedAt={resource.updatedAt}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Insight window"
          start={
            <Segments
              label="Purchases in the last"
              value={windowDays}
              onChange={setWindowDays}
              options={WINDOW_CHOICES.map((value) => ({ value, label: WINDOW_LABELS[value] }))}
            />
          }
        />
        {resource.lastError && insights && (
          <RefreshFailed
            quiet
            what="the latest customer insights"
            error={resource.lastError}
            onRetry={resource.reload}
          />
        )}
        {resource.error !== null && !insights && (
          <LoadFailed
            title="Could not load customer insights"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {(insights || resource.loading) && (
          <KpiRow label="Customer base summary">
            {summary ? (
              <>
                <StatTile
                  label="Customers who bought"
                  value={formatCount(summary.customers)}
                  hint={`${money(summary.spent)} spent, ${money(summary.average_order)} an order`}
                  icon={UsersIcon}
                />
                <StatTile
                  label="Came back"
                  value={formatPercent(summary.repeat_rate, 0)}
                  hint={
                    summary.typical_gap_days
                      ? `${formatCount(summary.repeat)} bought again, typically ${rhythmLabel(summary.typical_gap_days)}`
                      : 'Nobody has bought twice yet'
                  }
                  icon={RepeatIcon}
                />
                <StatTile
                  label="Best fifth of customers"
                  value={formatPercent(summary.top_fifth_share, 0)}
                  hint={concentrationNote(summary)}
                  tone={summary.top_fifth_share >= 80 ? 'warn' : 'neutral'}
                  icon={PieChartIcon}
                />
                <StatTile
                  label="Takings in doubt"
                  value={money(summary.at_risk_spent)}
                  hint={
                    summary.at_risk_customers
                      ? `${countOf(summary.at_risk_customers, 'customer')} ${summary.at_risk_customers === 1 ? 'is' : 'are'} late by their own rhythm`
                      : 'Everyone is buying on rhythm'
                  }
                  tone={summary.at_risk_customers ? 'warn' : 'good'}
                  icon={UserRoundXIcon}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {insights?.truncated && (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            More customers bought than one scoring reads; the smallest spenders were left out.
          </p>
        )}
        {insights && (
          <>
            {(insights.win_back.length > 0 || insights.best.length > 0 || query) && (
              <ErpToolbar
                label="Customer lists"
                start={
                  <>
                    <SearchField
                      label="Search customer lists"
                      value={query}
                      onChange={setQuery}
                      onClear={() => setQuery('')}
                      slashFocus
                      className="w-full max-w-sm"
                    />
                    <Segments
                      label="Contact method"
                      value={channel}
                      onChange={setChannel}
                      options={[
                        { value: 'all', label: 'All customers' },
                        { value: 'phone', label: 'Has phone' },
                        { value: 'email', label: 'Has email' },
                      ]}
                    />
                  </>
                }
                end={
                  <span role="status" className={cn(chromeText.sm, 'erp-num text-ink2')}>
                    Win back {winBack.length} of {insights.win_back.length} · Best customers{' '}
                    {best.length} of {insights.best.length}
                  </span>
                }
              />
            )}
            <ErpPanel title="Win back" collapsible={false}>
              {insights.win_back.length > 1 && (
                <ErpToolbar
                  label="Win-back priority"
                  start={
                    <Segments
                      label="Prioritize customers by"
                      value={priority}
                      onChange={setPriority}
                      options={[
                        { value: 'spent', label: 'Most spent' },
                        { value: 'late', label: 'Most overdue' },
                      ]}
                    />
                  }
                />
              )}
              <DataTable
                label="Customers to win back"
                columns={winBackColumns}
                rows={winBack}
                rowKey={scoreKey}
                empty={
                  insights.win_back.length > 0 && filtered
                    ? noMatch
                    : {
                        icon: <HeartHandshakeIcon />,
                        title: 'Nobody to win back',
                        hint: 'Every customer who bought in this window is still buying on rhythm.',
                      }
                }
              />
            </ErpPanel>
            <ErpPanel title="Segments">
              <DataTable
                label="Customer segments"
                columns={segmentColumns}
                rows={segments}
                rowKey={segmentKey}
                empty={{ icon: <PieChartIcon />, title: 'No purchases in this window' }}
              />
            </ErpPanel>
            <ErpPanel title="Best customers">
              <DataTable
                label="Best customers"
                columns={bestColumns}
                rows={best}
                rowKey={scoreKey}
                empty={
                  insights.best.length > 0 && filtered
                    ? noMatch
                    : {
                        icon: <SparklesIcon />,
                        title: 'No champions yet',
                        hint: 'Customers who buy lately, often and a lot will show here.',
                      }
                }
              />
            </ErpPanel>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
