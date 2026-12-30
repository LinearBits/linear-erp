import type { ReactNode } from 'react';
import { AwardIcon } from 'lucide-react';
import type { RecordExtensionProps } from '@linearbits/sdk';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { formatPoints } from '../lib/loyaltyHub';
import { CopyButton } from '@erp/components/CopyButton';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { useCustomerPoints } from '../lib/loyaltyApi';

function Figure({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 min-w-0 break-words text-ink')}>{children || '—'}</dd>
    </div>
  );
}

/** A customer's points, on their own page. */
export default function CustomerPointsPanel({ recordId }: RecordExtensionProps) {
  const points = useCustomerPoints(recordId);
  const error = points.lastError || points.error;
  if (error) {
    return <LoadFailed bare title="Could not load points." error={error} onRetry={points.reload} />;
  }
  if (points.data === undefined) return <Skeleton className="h-16 w-full" />;
  if (points.data === null) {
    return (
      <EmptyState
        className="py-4"
        icon={<AwardIcon />}
        title="Not enrolled"
        hint="Their first points open the account: a sale, or points given by hand."
      />
    );
  }
  const { balance, tier, earned, redeemed, joinedAt, status } = points.data;
  return (
    <div>
      <div className="mb-2 flex flex-wrap gap-2">
        <Btn variant="quiet" size="xs" disabled={points.loading} onClick={points.reload}>
          Refresh points
        </Btn>
        <CopyButton
          text="Copy points summary"
          value={`Balance: ${formatPoints(balance)} points\nEarned: ${formatPoints(earned)}\nRedeemed: ${formatPoints(redeemed)}\nTier: ${tier || '—'}`}
        />
      </div>
      <ErpGrid as="dl" min="7rem">
        <Figure label="Balance">
          <span className="erp-num">
            {formatPoints(balance)} {balance === 1 ? 'point' : 'points'}
          </span>
        </Figure>
        <Figure label="Tier">{tier}</Figure>
        <Figure label="Earned">
          <span className="erp-num">{formatPoints(earned)}</span>
        </Figure>
        <Figure label="Redeemed">
          <span className="erp-num">{formatPoints(redeemed)}</span>
        </Figure>
        <Figure label="Joined">{joinedAt && <Timestamp value={joinedAt} show="day" />}</Figure>
        <Figure label="Account">
          <span className="capitalize">{status}</span>
        </Figure>
      </ErpGrid>
    </div>
  );
}
