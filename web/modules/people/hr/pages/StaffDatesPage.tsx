import { CalendarCheck2Icon, CalendarX2Icon, FileTextIcon, ScrollTextIcon } from 'lucide-react';
import { EmptyState } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf } from '@erp/kit/format';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import type { StaffDate } from '../lib/staffDocuments';
import { StaffDateLine } from '../components/documents/StaffDateLine';
import { useStaffDates } from '../components/documents/useStaffDocuments';
import { ListSkeleton } from '../components/hub/PersonLine';

type Ahead = '30' | '60' | '180' | '366';
const AHEAD: readonly { readonly value: Ahead; readonly label: string }[] = [
  { value: '30', label: '30 days' },
  { value: '60', label: '60 days' },
  { value: '180', label: '6 months' },
  { value: '366', label: 'A year' },
];

function Dates({ rows }: { readonly rows: readonly StaffDate[] }) {
  return (
    <ul className="flex flex-col">
      {rows.map((date) => (
        <StaffDateLine key={`${date.kind}:${date.recordId}`} date={date} />
      ))}
    </ul>
  );
}

/**
 * `/erp/hr/expiring`: what runs out for the staff the viewer looks after. A date
 * leaves the list when a newer document, the next contract or a renewed course is
 * on record.
 */
export default function StaffDatesPage() {
  const [ahead, setAhead] = useQueryParam<Ahead>('ahead', '60', {
    allowed: AHEAD.map((a) => a.value),
  });
  const dates = useStaffDates(Number(ahead), true);
  const rows = dates.data ?? [];
  const past = rows.filter((d) => d.daysLeft < 0);
  const soon = rows.filter((d) => d.daysLeft >= 0);
  return (
    <ErpPage
      size="default"
      icon={CalendarX2Icon}
      eyebrow="HR"
      title="Coming up"
      description="Staff documents, contracts, probation periods and training that run out. Reminders go out 60, 30 and 7 days before, and on the day."
      actions={
        <>
          <ButtonLink
            to={erpModulePath('hr', 'documents')}
            variant="quiet"
            icon={<FileTextIcon className="size-3.5" />}
          >
            Staff documents
          </ButtonLink>
          <ButtonLink
            to={erpModulePath('hr', 'contracts')}
            variant="quiet"
            icon={<ScrollTextIcon className="size-3.5" />}
          >
            Contracts
          </ButtonLink>
          <RefreshButton
            loading={dates.loading}
            onClick={dates.reload}
            updatedAt={dates.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="How far ahead"
          start={
            <Segments<Ahead> label="Look ahead" value={ahead} onChange={setAhead} options={AHEAD} />
          }
        />
        {dates.data && dates.lastError && (
          <RefreshFailed
            quiet
            what="the dates that come up"
            error={dates.lastError}
            onRetry={dates.reload}
          />
        )}
        {dates.error && !dates.data ? (
          <LoadFailed
            title="Could not load the dates that come up."
            error={dates.error}
            onRetry={dates.reload}
          />
        ) : !dates.data ? (
          <div role="status" aria-label="Loading the dates that come up">
            <ListSkeleton />
          </div>
        ) : rows.length === 0 ? (
          <EmptyState
            icon={<CalendarCheck2Icon />}
            title="Nothing runs out"
            hint="Add staff documents and contracts with their dates, and they show here before they run out."
          />
        ) : (
          <>
            {past.length > 0 && (
              <ErpSection
                title="Already ran out"
                description={`${countOf(past.length, 'date')} passed with nothing newer on record.`}
                count={past.length}
                landmark
                padded
              >
                <Dates rows={past} />
              </ErpSection>
            )}
            {soon.length > 0 && (
              <ErpSection title="Runs out next" count={soon.length} landmark padded>
                <Dates rows={soon} />
              </ErpSection>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
