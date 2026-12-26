import { Building2Icon, StoreIcon, UsersIcon } from 'lucide-react';
import { formatCount } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpSection } from '@erp/components/PageKit';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { getWorkspaceUsage, type PlanUse } from '../lib/workspace';

const KINDS = [
  { key: 'people', label: 'People with access', icon: UsersIcon },
  { key: 'companies', label: 'Open companies', icon: Building2Icon },
  { key: 'tills', label: 'Tills in use', icon: StoreIcon },
] as const;

function room({ used, limit }: PlanUse): string {
  if (limit === null) return 'No limit';
  if (used > limit) return 'More than the plan covers. What you have stays.';
  return used === limit ? 'All taken' : `${formatCount(limit - used)} left`;
}

/** The workspace's people, companies and tills next to what its plan covers. */
export function PlanUsage() {
  const usage = useErpResource('access:usage:plan', getWorkspaceUsage);
  const data = usage.data;
  if (usage.error && !data) {
    return (
      <ErpSection title="What the plan covers" padded landmark>
        <LoadFailed
          bare
          title="Plan use could not load"
          error={usage.error}
          onRetry={usage.reload}
        />
      </ErpSection>
    );
  }
  return (
    <KpiRow
      label={data?.plan ? `What the ${data.plan} plan covers` : 'People, companies and tills'}
      className="xl:grid-cols-3"
      busy={usage.loading}
    >
      {KINDS.map(({ key, label, icon }) => {
        const use = data?.[key];
        if (!data) return <StatTileSkeleton key={key} />;
        return (
          use && (
            <StatTile
              key={key}
              label={label}
              icon={icon}
              value={
                use.limit === null
                  ? formatCount(use.used)
                  : `${formatCount(use.used)} of ${formatCount(use.limit)}`
              }
              hint={room(use)}
              tone={use.limit !== null && use.used >= use.limit ? 'warn' : 'neutral'}
            />
          )
        );
      })}
    </KpiRow>
  );
}
