import { LayersIcon } from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { ErpSection } from '@erp/components/PageKit';
import { LoadFailed } from '@erp/components/HubParts';
import type { ReadState } from '../lib/readState';

/** How the accounts split across tiers, each as a share of them. */
export function TierMixPanel({
  tiers,
  accounts,
  state,
}: {
  readonly tiers: readonly { readonly tier: string; readonly count: number }[];
  /** Accounts the split was counted from. */
  readonly accounts: number;
  readonly state: ReadState;
}) {
  return (
    <ErpSection
      title="Members by tier"
      icon={LayersIcon}
      count={state.loading || state.error ? undefined : accounts}
      padded
    >
      {state.error ? (
        <LoadFailed title="Could not load loyalty accounts." error={state.error} bare quiet />
      ) : state.loading ? (
        <Skeleton className="h-20 w-full" />
      ) : tiers.length === 0 ? (
        <EmptyState
          className="py-4"
          title="No members yet"
          hint="Enrolled customers show here by the tier they hold."
        />
      ) : (
        <BreakdownList
          label="Members per tier"
          rows={tiers.map((t) => ({
            key: t.tier,
            name: t.tier,
            value: formatCount(t.count),
            share: accounts ? t.count / accounts : 0,
          }))}
        />
      )}
    </ErpSection>
  );
}
