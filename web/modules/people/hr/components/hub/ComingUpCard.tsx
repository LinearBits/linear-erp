import { CalendarCheck2Icon } from 'lucide-react';
import { EmptyState } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { SeeAll } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { StaffDateLine } from '../documents/StaffDateLine';
import type { useStaffDates } from '../documents/useStaffDocuments';
import { ListSkeleton } from './PersonLine';

const SHOWN = 6;

/** The hub's permits, contracts, probation periods and training that run out soon. */
export function ComingUpCard({ dates }: { readonly dates: ReturnType<typeof useStaffDates> }) {
  const rows = dates.data ?? [];
  return (
    <ErpSection
      title="Coming up"
      description="Permits, contracts, probation and training that run out in 60 days, or already did."
      count={dates.data ? rows.length : undefined}
      landmark
      padded
      actions={
        rows.length > SHOWN ? (
          <SeeAll to={erpModulePath('hr', 'expiring')}>{`All ${formatCount(rows.length)}`}</SeeAll>
        ) : undefined
      }
    >
      {dates.error && !dates.data ? (
        <LoadFailed
          title="Could not load the dates that come up."
          bare
          error={dates.error}
          onRetry={dates.reload}
        />
      ) : !dates.data ? (
        <ListSkeleton />
      ) : rows.length === 0 ? (
        <EmptyState
          icon={<CalendarCheck2Icon />}
          title="Nothing runs out soon"
          hint="Dates come from staff documents, contracts, probation and training."
        />
      ) : (
        <ul className="flex flex-col">
          {rows.slice(0, SHOWN).map((date) => (
            <StaffDateLine key={`${date.kind}:${date.recordId}`} date={date} />
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
