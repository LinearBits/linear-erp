import { TrendingUpIcon } from 'lucide-react';
import { Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import type { MonthlyActuals, PlanPoint } from '../lib/budgetGrid';
import { PlanChart } from './PlanChart';

/** The planner's chart of each month's budget against the posted figures and the forecast. */
export function PlanForecast({
  actual,
  points,
  money,
  compactMoney,
  resetKeys,
}: {
  readonly actual: ErpResource<MonthlyActuals>;
  readonly points: readonly PlanPoint[];
  readonly money: (value: number) => string;
  readonly compactMoney: (value: number) => string;
  readonly resetKeys: readonly unknown[];
}) {
  return (
    <ErpSection
      title="Forecast against actual"
      icon={TrendingUpIcon}
      landmark
      padded
      resetKeys={resetKeys}
    >
      {actual.error && !actual.data ? (
        <LoadFailed
          title="Could not load the posted figures"
          error={actual.error}
          onRetry={actual.reload}
          bare
        />
      ) : actual.loading && !actual.data ? (
        <Skeleton ariaLabel="Loading the posted figures" className="h-52 w-full" />
      ) : (
        <ErpStack tight>
          {actual.error && (
            <RefreshFailed
              quiet
              what="the latest posted figures"
              error={actual.error}
              onRetry={actual.reload}
            />
          )}
          <PlanChart points={points} formatValue={money} formatAxis={compactMoney} />
        </ErpStack>
      )}
    </ErpSection>
  );
}
