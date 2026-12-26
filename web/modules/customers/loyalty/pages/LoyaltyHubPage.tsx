import { useMemo, useState } from 'react';
import {
  AwardIcon,
  CalculatorIcon,
  CoinsIcon,
  GiftIcon,
  SlidersHorizontalIcon,
  SparklesIcon,
  UsersIcon,
} from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, dayRangeLabel, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { StatTile } from '@erp/components/charts/StatParts';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpStack } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { KpiStrip, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { AdjustPointsSheet } from '../components/AdjustPointsSheet';
import { ActivityPanel, PointsTrendPanel, SourcesPanel } from '../components/LedgerPanels';
import { PointsSimulatorSheet } from '../components/PointsSimulatorSheet';
import { ProgramsPanel } from '../components/ProgramsPanel';
import { TierLadderPanel } from '../components/TierLadderPanel';
import { TierMixPanel } from '../components/TierMixPanel';
import { TopMembersPanel } from '../components/TopMembersPanel';
import {
  awardedPerDay,
  bySource,
  NOT_REDEEMABLE,
  outstandingPoints,
  summarizeLedger,
  tierMix,
  topMembers,
} from '../lib/loyaltyHub';
import { readStateOf } from '../lib/readState';
import {
  ACCOUNT_SAMPLE,
  LEDGER_CAP,
  useHubAccounts,
  useHubLedger,
  useHubPrograms,
  useLadderTiers,
} from '../lib/loyaltyApi';

type Span = '7' | '30' | '90';
const SPANS: readonly { value: Span; label: string }[] = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
];
const SPAN_VALUES = SPANS.map((s) => s.value);
const NO_ROWS: readonly ErpRecord[] = [];
const NOT_LOADED = '—';

/**
 * `/erp/loyalty`: the loyalty hub (linear-erp `LoyaltyHub`): points awarded
 * and redeemed over a window, who holds the most, how members split across
 * tiers, and what each program pays back.
 */
export default function LoyaltyHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const [span, setSpan] = useScreenPref<Span>('window', '30', { allowed: SPAN_VALUES });
  const [simOpen, setSimOpen] = useState(false);
  const today = localIsoDay();
  const from = addDays(today, -(Number(span) - 1));
  const ledgerOn = can('loyalty_ledgers:view');
  const programsOn = can('loyalty_programs:view');
  const enabledModules = useErpBootstrap().data?.enabledModules;
  const ladderOn =
    areBackendCodesEnabled(['memberships'], enabledModules) && can('membership_tiers:view');

  const ledger = useHubLedger(from, ledgerOn);
  const accounts = useHubAccounts();
  const programs = useHubPrograms(programsOn);
  const ladderTiers = useLadderTiers(ladderOn);
  const readAt = [
    accounts.updatedAt,
    ladderTiers.updatedAt,
    ...(ledgerOn ? [ledger.updatedAt] : []),
    ...(programsOn ? [programs.updatedAt] : []),
  ];

  const ledgerRows = ledger.data?.rows ?? NO_ROWS;
  const summary = useMemo(
    () => (ledger.data ? summarizeLedger(ledger.data.rows) : null),
    [ledger.data],
  );
  const trend = useMemo(
    () => (ledger.data ? awardedPerDay(ledger.data.rows, from, today) : []),
    [ledger.data, from, today],
  );
  const sources = useMemo(() => bySource(ledgerRows), [ledgerRows]);
  const sample = accounts.data?.sample ?? NO_ROWS;
  const sampled = (accounts.data?.total ?? 0) > sample.length;
  const leaders = useMemo(() => topMembers(sample), [sample]);
  const tiers = useMemo(() => tierMix(sample), [sample]);
  const outstanding = useMemo(() => outstandingPoints(sample), [sample]);
  /** What checkout pays for a point; 0 when it pays nothing, null when unknown here. */
  const pointValue = programs.data?.pointValue ?? null;
  const windowLabel = dayRangeLabel(from, today);
  const ledgerState = readStateOf(ledger);
  const accountsState = readStateOf(accounts);
  const sampleNote = (verb: string) =>
    sampled ? `${verb} among the latest ${ACCOUNT_SAMPLE} accounts.` : undefined;

  const mayAdjust = can('loyalty:edit');
  const [adjustFor, setAdjustFor] = useQueryParam('adjust', '');
  const [adjustOpen, setAdjustOpen] = useState(false);
  const closeAdjust = () => {
    setAdjustOpen(false);
    if (adjustFor) setAdjustFor(null);
  };

  return (
    <ErpPage
      size="default"
      icon={AwardIcon}
      eyebrow="Loyalty"
      title="Loyalty"
      description="Points awarded and redeemed, who holds the most, and what each program pays back."
      actions={
        <>
          <Segments<Span> label="Window" value={span} onChange={setSpan} options={SPANS} />
          <Btn
            variant="quiet"
            icon={<CalculatorIcon className="size-3.5" />}
            onClick={() => setSimOpen(true)}
          >
            Points simulator
          </Btn>
          <RefreshButton
            loading={ledger.loading || accounts.loading || programs.loading || ladderTiers.loading}
            updatedAt={readAt}
            onClick={() => {
              ledger.reload();
              accounts.reload();
              programs.reload();
              ladderTiers.reload();
            }}
          />
          {mayAdjust && (
            <Btn
              variant="ghost"
              icon={<SlidersHorizontalIcon className="size-3.5" />}
              onClick={() => setAdjustOpen(true)}
            >
              Adjust points
            </Btn>
          )}
        </>
      }
    >
      <ErpStack>
        <StudioQuickActions
          label="Loyalty shortcuts"
          actions={
            [
              {
                id: 'accounts',
                label: 'Members',
                icon: UsersIcon,
                to: erpModulePath('loyalty', 'accounts'),
              },
              ...(ledgerOn
                ? [
                    {
                      id: 'ledger',
                      label: 'Points ledger',
                      icon: CoinsIcon,
                      to: erpModulePath('loyalty', 'ledger'),
                    },
                  ]
                : []),
              ...(programsOn
                ? [
                    {
                      id: 'programs',
                      label: 'Programs',
                      icon: AwardIcon,
                      to: erpModulePath('loyalty', 'programs'),
                    },
                  ]
                : []),
              {
                id: 'rewards',
                label: 'Rewards',
                icon: GiftIcon,
                to: erpModulePath('loyalty', 'rewards'),
              },
              {
                id: 'sim',
                label: 'Simulator',
                icon: CalculatorIcon,
                onClick: () => setSimOpen(true),
              },
            ] satisfies StudioQuickAction[]
          }
        />
        <PanelBoundary what="the loyalty figures" resetKeys={[span]}>
          {!accounts.data && !accounts.error ? (
            <KpiStripSkeleton count={ledgerOn ? 4 : 2} />
          ) : (
            <KpiStrip label="Loyalty figures" busy={accounts.loading || ledger.loading}>
              <StatTile
                label="Members"
                value={accounts.data ? formatCount(accounts.data.total) : NOT_LOADED}
                hint={accounts.data ? `${formatCount(accounts.data.active)} active` : undefined}
                icon={UsersIcon}
                to={erpModulePath('loyalty', 'accounts')}
              />
              {ledgerOn && (
                <StatTile
                  label="Points awarded"
                  value={summary ? formatCount(summary.awarded) : ledger.error ? NOT_LOADED : '…'}
                  hint={
                    summary
                      ? `${countOf(summary.activeCustomers, 'customer')} · ${windowLabel}`
                      : windowLabel
                  }
                  icon={SparklesIcon}
                  tone="good"
                  spark={trend.length > 1 ? trend.map((p) => p.value) : undefined}
                />
              )}
              {ledgerOn && (
                <StatTile
                  label="Points redeemed"
                  value={summary ? formatCount(summary.redeemed) : ledger.error ? NOT_LOADED : '…'}
                  hint={
                    summary && summary.awarded > 0
                      ? `${formatPercent((summary.redeemed / summary.awarded) * 100, 0)} of awarded`
                      : windowLabel
                  }
                  icon={GiftIcon}
                />
              )}
              <StatTile
                label="Points outstanding"
                value={accounts.data ? formatCount(outstanding) : NOT_LOADED}
                hint={
                  !accounts.data
                    ? undefined
                    : pointValue !== null && pointValue > 0
                      ? `≈ ${formatMoney(outstanding * pointValue, currency)} owed${sampled ? ` · latest ${ACCOUNT_SAMPLE} accounts` : ''}`
                      : pointValue === 0
                        ? NOT_REDEEMABLE
                        : sampled
                          ? `Across the latest ${ACCOUNT_SAMPLE} accounts`
                          : 'On active accounts'
                }
                icon={CoinsIcon}
              />
            </KpiStrip>
          )}
        </PanelBoundary>

        {ledgerOn && (
          <PointsTrendPanel
            trend={trend}
            summary={summary}
            state={ledgerState}
            windowLabel={windowLabel}
            note={
              ledger.data?.capped
                ? `Counted from the latest ${formatCount(LEDGER_CAP)} ledger entries.`
                : undefined
            }
          />
        )}

        <ErpColumns cols={2}>
          <TopMembersPanel
            leaders={leaders}
            state={accountsState}
            note={sampleNote('Ranked')}
            pointValue={pointValue ?? 0}
            currency={currency}
          />

          <ErpStack>
            <TierMixPanel
              tiers={tiers}
              accounts={sample.length}
              state={accountsState}
              note={sampleNote('Counted')}
            />
            {programsOn && (
              <ProgramsPanel
                programs={programs.data?.items}
                total={programs.data?.total}
                state={readStateOf(programs)}
                currency={currency}
              />
            )}
          </ErpStack>

          <TierLadderPanel
            accounts={sample}
            accountsState={accountsState}
            tiers={ladderTiers.data?.items}
            tiersState={readStateOf(ladderTiers)}
          />

          {ledgerOn && (
            <SourcesPanel sources={sources} state={ledgerState} windowLabel={windowLabel} />
          )}
        </ErpColumns>

        {ledgerOn && (
          <ActivityPanel rows={ledgerRows} state={ledgerState} windowLabel={windowLabel} />
        )}
      </ErpStack>
      {mayAdjust && (
        <AdjustPointsSheet
          key={adjustFor || 'adjust'}
          open={adjustOpen || adjustFor !== ''}
          onClose={closeAdjust}
          customerId={adjustFor}
        />
      )}
      <PointsSimulatorSheet open={simOpen} onClose={() => setSimOpen(false)} />
    </ErpPage>
  );
}
