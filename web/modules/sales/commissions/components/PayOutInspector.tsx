import { BanknoteIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed as LoadFailedPanel } from '@erp/components/HubParts';
import type { SellerRow } from '../lib/leaderboard';
import { OwedList } from './Leaderboard';

/** "To pay out": approved, unpaid commission per employee, whenever it was earned. */
export function PayOutInspector({
  owed,
  rows,
  names,
  money,
  mayEdit,
}: {
  readonly owed: Pick<ErpResource<unknown>, 'data' | 'error' | 'reload'>;
  readonly rows: readonly SellerRow[];
  readonly names: ReadonlyMap<string, string>;
  readonly money: (value: number) => string;
  readonly mayEdit: boolean;
}) {
  if (owed.error && !owed.data) {
    return (
      <LoadFailedPanel
        bare
        title="Could not load approved entries."
        error={owed.error}
        onRetry={owed.reload}
      />
    );
  }
  return (
    <div className="p-1.5">
      {owed.error && (
        <LoadFailed
          quiet
          className="m-1.5"
          what="approved entries"
          error={owed.error}
          onRetry={owed.reload}
        />
      )}
      {!owed.data ? (
        <Skeleton className="m-1.5 h-24" />
      ) : rows.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<BanknoteIcon />}
          title="Nothing waiting to be paid"
          hint="Approved entries wait here until they are marked paid."
        />
      ) : (
        <OwedList rows={rows} names={names} money={money} />
      )}
      {mayEdit && rows.length > 0 && (
        <p className={cn(chromeText.xs, 'px-1.5 pt-1.5 text-ink3')}>
          Mark entries paid in cash or by bank from the approved list; each posts its payment. A
          negative adjustment comes off the same employee’s payout: mark it paid together with the
          commission it reduces.
        </p>
      )}
    </div>
  );
}
