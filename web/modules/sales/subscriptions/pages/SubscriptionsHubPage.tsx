import { useEffect, useMemo, useState } from 'react';
import {
  AlarmClockIcon,
  CalendarClockIcon,
  ChartPieIcon,
  CirclePauseIcon,
  LayersIcon,
  PlusIcon,
  RepeatIcon,
  TrendingDownIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, INPUT_CLS, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayLongLabel, isoDayOf, localIsoDay } from '@erp/kit/days';
import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { ErpPage } from '@erp/components/ErpPage';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpColumns, ErpSection, ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { NewButton } from '@erp/components/NewButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import {
  KpiStrip,
  KpiStripSkeleton,
  LoadFailed as RefreshFailed,
  SeeAll,
} from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { loadSubscriptions, STATUSES } from '../lib/subscriptionsData';
import {
  cancelledSince,
  billingProblem,
  churnRate,
  cycleLabel,
  monthlyAmount,
  planMix,
  quickActions,
  recurringRevenue,
  renewalsDue,
  subscriptionCurrency,
  subscriptionNote,
  subscriptionTotals,
} from '../lib/subscriptionsHub';
import { SUBSCRIPTION_STATUSES } from '../lib/statuses';
import { DeferredRevenue } from '../components/DeferredRevenue';
import { NextBill } from '../components/NextBill';
import { StepDialog, type PendingStep } from '../components/StepDialog';
import { stepKey, SubList } from '../components/SubscriptionList';

const CHURN_DAYS = 30;

type Horizon = '7' | '14' | '30';
const HORIZONS: readonly { value: Horizon; label: string; phrase: string }[] = [
  { value: '7', label: '7 days', phrase: 'the next week' },
  { value: '14', label: '14 days', phrase: 'the next two weeks' },
  { value: '30', label: '30 days', phrase: 'the next 30 days' },
];
const HORIZON_VALUES = HORIZONS.map((h) => h.value);

/**
 * `/erp/subscriptions`: recurring revenue (linear-erp `domains/subscriptions`
 * dashboard): monthly recurring revenue, what is active, overdue, and
 * paused, cancellations over the last 30 days, renewals coming up, and
 * pause / resume / cancel without leaving the page.
 */
export default function SubscriptionsHubPage() {
  const can = useErpCan();
  const toast = useToast();
  const currency = useErpCurrency();
  const money = (totals: ReadonlyMap<string | undefined, number>, multiplier = 1) =>
    [...totals].map(([code, amount]) => formatMoney(amount * multiplier, code)).join(' · ') ||
    formatMoney(0, currency);
  const [horizonDays, setHorizonDays] = useScreenPref<Horizon>('renewalDays', '14', {
    allowed: HORIZON_VALUES,
  });
  const [perMonth, setPerMonth] = useScreenPref<boolean>('monthlyAmounts', false);
  const [day, setDay] = useState('');
  const [followUp, setFollowUp] = useState(false);
  const horizonPhrase = HORIZONS.find((h) => h.value === horizonDays)?.phrase ?? '';
  const today = localIsoDay();
  const horizon = addDays(today, Number(horizonDays));
  const churnFrom = addDays(today, -(CHURN_DAYS - 1));
  const data = useReviewResource(`entity:CustomerSubscription:hub:${churnFrom}`, (signal) =>
    loadSubscriptions(signal, churnFrom),
  );
  const [pending, setPending] = useState<PendingStep | null>(null);
  const [runningStep, setRunningStep] = useState<string | null>(null);
  const firstLoad = data.loading && !data.data;
  const failed = Boolean(data.error) && !data.data;

  const billing = useMemo(() => data.data?.billing ?? [], [data.data]);
  const mrr = useMemo(() => recurringRevenue(billing, currency), [billing, currency]);
  const due = useMemo(() => renewalsDue(billing, horizon), [billing, horizon]);
  const dates = useMemo(
    () => [...new Set(due.map((row) => isoDayOf(row['next_billing_date'])))],
    [due],
  );
  const visibleDue = due.filter((row) => {
    const next = isoDayOf(row['next_billing_date']);
    return (
      (!day || next === day) &&
      (!followUp || Boolean(next && next < today) || Boolean(billingProblem(row, today)))
    );
  });
  const dueTotal = subscriptionTotals(visibleDue, currency);
  const overdue = useMemo(
    () => billing.filter((s) => String(s['status'] ?? '') === 'overdue'),
    [billing],
  );
  const left = useMemo(
    () => cancelledSince(data.data?.cancelled ?? [], churnFrom),
    [data.data, churnFrom],
  );
  const lostMrr = subscriptionTotals(left, currency, monthlyAmount);
  const counts = data.data?.counts;
  const running = counts ? counts.active + counts.overdue + counts.paused : 0;
  const churn = churnRate(left.length, running);
  const plans = useMemo(() => planMix(billing, currency), [billing, currency]);

  const allowed = (ids: readonly string[]) => (row: ErpRecord) =>
    data.error ? [] : quickActions(row, ids, can);
  const amountOf = (row: ErpRecord) => {
    const rowCurrency = subscriptionCurrency(row, currency);
    return perMonth
      ? `${formatMoney(monthlyAmount(row), rowCurrency)}/mo`
      : formatMoney(Number(row['amount']) || 0, rowCurrency);
  };

  const currentStep = ({ record, action }: PendingStep) => {
    if (!data.data || data.error) return false;
    const matches = (row: ErpRecord) => row.id === record.id && row['status'] === record['status'];
    const current = billing.find(matches) ?? data.data.paused.find(matches);
    return !!current && quickActions(current, [action.id], can).length > 0;
  };
  const confirmation = pending && currentStep(pending) ? pending : null;
  useEffect(() => {
    if (pending && !confirmation) setPending(null);
  }, [pending, confirmation]);

  const run = async ({ record, action }: PendingStep, reason = '') => {
    if (runningStep || !currentStep({ record, action })) return;
    setRunningStep(stepKey(record, action));
    try {
      await action.run(record, reason ? { reason } : {});
      toast.push(action.done, 'success');
      invalidateErpResources('entity:CustomerSubscription:');
      setPending(null);
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'That step did not go through.',
        'error',
      );
    } finally {
      setRunningStep(null);
    }
  };
  const onAction = (record: ErpRecord, action: ErpEntityAction) =>
    action.confirm || action.reason ? setPending({ record, action }) : void run({ record, action });
  const list = erpModulePath('subscriptions', 'customers');
  const listProps = {
    loading: firstLoad,
    amountOf,
    noteOf: (row: ErpRecord) => subscriptionNote(row, today),
    onAction,
    running: runningStep,
    showInvoices: can('invoices:view'),
  } as const;

  return (
    <ErpPage
      size="large"
      icon={RepeatIcon}
      eyebrow="Subscriptions"
      title="Subscriptions"
      description="Recurring revenue, renewals coming up, and who paused or left."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'subscriptions.dunning_policy',
              title: 'Subscription dunning policy',
            }}
          >
            Dunning policy flow
          </LogicFlowButton>
          <RefreshButton loading={data.loading} onClick={data.reload} updatedAt={data.updatedAt} />
          {can('customer_subscriptions:create') && (
            <NewButton noun="subscription" to={`${list}?new=1`} />
          )}
        </>
      }
    >
      <ErpStack>
        {failed ? (
          <LoadFailed
            title="Could not load subscriptions."
            error={data.error}
            onRetry={data.reload}
          />
        ) : (
          data.error && (
            <RefreshFailed quiet what="subscriptions" error={data.error} onRetry={data.reload} />
          )
        )}
        {counts ? (
          <KpiStrip label="Subscription figures" busy={data.loading}>
            <StatTile
              label="Monthly recurring"
              value={money(mrr)}
              hint={`${money(mrr, 12)} a year`}
              icon={WalletIcon}
              tone="good"
            />
            <StatTile
              label="Active"
              value={formatCount(counts.active)}
              hint={`${formatCount(counts.pending)} waiting to start`}
              icon={RepeatIcon}
              to={`${list}?status=active`}
            />
            <StatTile
              label="Overdue"
              value={formatCount(counts.overdue)}
              icon={AlarmClockIcon}
              tone={counts.overdue > 0 ? 'bad' : 'neutral'}
              to={`${list}?status=overdue`}
            />
            <StatTile
              label="Paused"
              value={formatCount(counts.paused)}
              icon={CirclePauseIcon}
              to={`${list}?status=paused`}
            />
            <StatTile
              label="Churn, 30 days"
              value={churn === null ? '—' : formatPercent(churn * 100)}
              hint={`${formatCount(left.length)} cancelled · ${money(lostMrr)}/mo lost`}
              icon={TrendingDownIcon}
              tone={left.length > 0 ? 'warn' : 'neutral'}
              to={`${list}?status=cancelled`}
            />
          </KpiStrip>
        ) : (
          !failed && <KpiStripSkeleton count={5} />
        )}

        {counts && (
          <ErpSection title="By status" icon={ChartPieIcon} padded>
            <StatusMix
              label="Subscriptions by status"
              parts={STATUSES.map((status) => {
                const option = SUBSCRIPTION_STATUSES.find((o) => o.value === status);
                return {
                  key: status,
                  label: option?.label ?? status,
                  count: counts[status],
                  tone: option?.tone ?? 'neutral',
                };
              })}
            />
          </ErpSection>
        )}

        {!failed && (
          <>
            <ErpToolbar
              label="Subscription lists"
              start={
                <Segments<Horizon>
                  label="Renews within"
                  value={horizonDays}
                  onChange={(value) => {
                    setDay('');
                    setHorizonDays(value);
                  }}
                  options={HORIZONS}
                />
              }
              end={
                <ErpSwitch label="Amounts per month" checked={perMonth} onChange={setPerMonth} />
              }
            />

            <ErpColumns cols={2}>
              <ErpSection
                id="renewals"
                title={`Renewals due through ${dayLongLabel(horizon)}`}
                icon={CalendarClockIcon}
                count={data.data ? visibleDue.length : undefined}
                resetKeys={[horizonDays]}
                landmark
                actions={
                  data.data && (
                    <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
                      {`${money(dueTotal)} due`}
                    </span>
                  )
                }
                bodyClassName="p-1.5"
              >
                {due.length > 0 && (
                  <ErpToolbar
                    label="Renewal filters"
                    start={
                      <>
                        <select
                          className={cn(INPUT_CLS, 'w-auto max-w-full')}
                          aria-label="Billing day"
                          value={day}
                          onChange={(event) => setDay(event.target.value)}
                        >
                          <option value="">All billing days</option>
                          {day && !dates.includes(day) && (
                            <option value={day}>{dayLongLabel(day)}</option>
                          )}
                          {dates.map(
                            (date) =>
                              date && (
                                <option key={date} value={date}>
                                  {date === today ? 'Today' : dayLongLabel(date)}
                                </option>
                              ),
                          )}
                        </select>
                        <ErpSwitch
                          label="Needs follow-up"
                          checked={followUp}
                          onChange={setFollowUp}
                        />
                      </>
                    }
                  />
                )}
                <SubList
                  {...listProps}
                  label="Renewals coming up"
                  rows={visibleDue}
                  pageSize={10}
                  key={`${horizonDays}:${day}:${followUp}`}
                  total={visibleDue.length}
                  empty={
                    <EmptyState
                      className="py-5"
                      icon={<CalendarClockIcon />}
                      title={
                        day || followUp
                          ? 'No matching renewals'
                          : `Nothing renews in ${horizonPhrase}`
                      }
                      action={
                        day || followUp ? (
                          <Btn
                            size="xs"
                            variant="ghost"
                            onClick={() => {
                              setDay('');
                              setFollowUp(false);
                            }}
                          >
                            Clear renewal filters
                          </Btn>
                        ) : (
                          horizonDays !== '30' && (
                            <Btn size="xs" variant="ghost" onClick={() => setHorizonDays('30')}>
                              Look 30 days ahead
                            </Btn>
                          )
                        )
                      }
                    />
                  }
                  metaOf={(row) => (
                    <>
                      {(isoDayOf(row['next_billing_date']) ?? '') < today && 'Past due · '}
                      <NextBill row={row} short />
                    </>
                  )}
                  actionsOf={allowed(['pause'])}
                />
              </ErpSection>

              <ErpSection
                title="Overdue"
                icon={AlarmClockIcon}
                count={counts?.overdue}
                landmark
                actions={<SeeAll to={`${list}?status=overdue`}>All overdue</SeeAll>}
                bodyClassName="p-1.5"
              >
                <SubList
                  {...listProps}
                  label="Overdue subscriptions"
                  rows={overdue}
                  total={counts?.overdue}
                  empty={
                    <EmptyState
                      className="py-5"
                      icon={<AlarmClockIcon />}
                      title="Nobody is behind on payment"
                    />
                  }
                  metaOf={(row) =>
                    isoDayOf(row['next_billing_date']) ? (
                      <>
                        due <NextBill row={row} />
                      </>
                    ) : null
                  }
                  actionsOf={allowed(['cancel'])}
                />
              </ErpSection>

              <ErpSection
                title="Paused"
                icon={CirclePauseIcon}
                count={counts?.paused}
                landmark
                actions={<SeeAll to={`${list}?status=paused`}>All paused</SeeAll>}
                bodyClassName="p-1.5"
              >
                <SubList
                  {...listProps}
                  label="Paused subscriptions"
                  rows={data.data?.paused ?? []}
                  total={counts?.paused}
                  empty={
                    <EmptyState
                      className="py-5"
                      icon={<CirclePauseIcon />}
                      title="No paused subscriptions"
                    />
                  }
                  metaOf={(row) => cycleLabel(row['billing_cycle'])}
                  actionsOf={allowed(['resume', 'cancel'])}
                />
              </ErpSection>

              <ErpSection
                title="Recurring revenue by plan"
                icon={LayersIcon}
                count={data.data ? plans.length : undefined}
                actions={<SeeAll to={erpModulePath('subscriptions', 'plans')}>Plans</SeeAll>}
                padded
              >
                {firstLoad ? (
                  <Skeleton className="h-24" ariaLabel="Loading revenue by plan" />
                ) : plans.length === 0 ? (
                  <EmptyState
                    className="py-3"
                    icon={<LayersIcon />}
                    title="No subscriptions bill yet"
                    hint="Revenue per plan shows once a subscription is active."
                    action={
                      can('customer_subscriptions:create') && (
                        <ButtonLink
                          to={`${list}?new=1`}
                          size="xs"
                          icon={<PlusIcon className="size-3" />}
                        >
                          New subscription
                        </ButtonLink>
                      )
                    }
                  />
                ) : (
                  <BreakdownList
                    label="Monthly recurring revenue per plan"
                    rows={plans.slice(0, 8).map((p) => {
                      const currencyTotal = mrr.get(p.currency) ?? 0;
                      return {
                        key: JSON.stringify([p.plan, p.currency]),
                        name: p.plan,
                        detail: countOf(p.count, 'subscription'),
                        value: `${formatMoney(p.mrr, p.currency)}/mo`,
                        share: currencyTotal > 0 ? p.mrr / currencyTotal : 0,
                      };
                    })}
                  />
                )}
              </ErpSection>
            </ErpColumns>
            <DeferredRevenue enabled={can('invoices:view')} />
          </>
        )}
      </ErpStack>
      <StepDialog
        pending={confirmation}
        busy={runningStep !== null}
        onRun={(step, reason) => void run(step, reason)}
        onClose={() => setPending(null)}
      />
    </ErpPage>
  );
}
