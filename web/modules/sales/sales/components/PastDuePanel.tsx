import { AlarmClockIcon } from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed as SectionLoadFailed } from '@erp/components/HubParts';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import type { AgingBucket } from '../lib/overview';
import { PastDueList } from './OverviewLists';

/** The past-due section's body: the aging and oldest invoices, or what stands in for them. */
export function PastDuePanel({
  unpaid,
  aging,
  rows,
  today,
  currency,
  compact,
}: {
  readonly unpaid: ErpResource<EntityPage>;
  readonly aging: readonly AgingBucket[];
  readonly rows: readonly ErpRecord[];
  readonly today: string;
  readonly currency: string | undefined;
  readonly compact: (value: number) => string;
}) {
  return (
    <>
      {unpaid.error && unpaid.data && (
        <LoadFailed what="unpaid invoices" error={unpaid.error} onRetry={unpaid.reload} quiet />
      )}
      {unpaid.error && !unpaid.data ? (
        <SectionLoadFailed
          title="Could not load unpaid invoices."
          error={unpaid.error}
          onRetry={unpaid.reload}
          bare
        />
      ) : unpaid.loading && !unpaid.data ? (
        <Skeleton className="h-32 w-full" />
      ) : rows.length === 0 ? (
        <EmptyState
          className="py-6"
          icon={<AlarmClockIcon />}
          title="Nothing past due"
          hint={
            unpaid.data && unpaid.data.total > unpaid.data.items.length
              ? 'No overdue invoices in the loaded records.'
              : `No unpaid invoices in ${currency || 'this currency'} are past their due date.`
          }
        />
      ) : (
        <PastDueList
          key={currency}
          aging={aging}
          rows={rows}
          today={today}
          currency={currency}
          compact={compact}
        />
      )}
    </>
  );
}
