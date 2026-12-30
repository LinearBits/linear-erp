import { CalendarCheck2Icon, CalendarX2Icon, FileTextIcon, ScrollTextIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, INPUT_CLS } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, showingOf } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { dueLabel, type StaffDate } from '../lib/staffDocuments';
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
const KINDS = [
  { value: 'document', label: 'Staff documents' },
  { value: 'contract', label: 'Contracts' },
  { value: 'probation', label: 'Probation' },
  { value: 'training', label: 'Training' },
] as const;
const WHEN = [
  { value: 'expired', label: 'Already expired' },
  { value: 'today', label: 'Due today' },
  { value: 'week', label: 'Next 7 days' },
  { value: 'later', label: 'After 7 days' },
] as const;

function Dates({ rows }: { readonly rows: readonly StaffDate[] }) {
  return (
    <ul className="flex flex-col">
      {rows.map((date) => (
        <StaffDateLine
          key={`${date.kind}:${date.recordId || date.employeeId}:${date.due}:${date.what}`}
          date={date}
        />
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
  const can = useErpCan();
  const [query, setQuery] = useQueryText('q');
  const [kind, setKind] = useQueryParam<string>('kind', '', { allowed: KINDS.map((k) => k.value) });
  const [when, setWhen] = useQueryParam<string>('when', '', { allowed: WHEN.map((w) => w.value) });
  const [ahead, setAhead] = useQueryParam<Ahead>('ahead', '60', {
    allowed: AHEAD.map((a) => a.value),
  });
  const allowed = can('employeedocument:approve');
  const dates = useStaffDates(Number(ahead), allowed);
  const error = dates.lastError ?? dates.error;
  const matches = matchTerms(query);
  const rows = (dates.data ?? []).filter((date) => {
    if (kind && date.kind !== kind) return false;
    if (!matches(date.employeeName, date.what, date.due)) return false;
    if (when === 'expired') return date.daysLeft < 0;
    if (when === 'today') return date.daysLeft === 0;
    if (when === 'week') return date.daysLeft > 0 && date.daysLeft <= 7;
    if (when === 'later') return date.daysLeft > 7;
    return true;
  });
  const clearFilters = () => {
    setQuery('');
    setKind(null);
    setWhen(null);
  };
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
          {can('employeedocument:view') && (
            <ButtonLink
              to={erpModulePath('hr', 'documents')}
              variant="quiet"
              icon={<FileTextIcon className="size-3.5" />}
            >
              Staff documents
            </ButtonLink>
          )}
          {can('employmentcontract:view') && (
            <ButtonLink
              to={erpModulePath('hr', 'contracts')}
              variant="quiet"
              icon={<ScrollTextIcon className="size-3.5" />}
            >
              Contracts
            </ButtonLink>
          )}
          <ReportCsvButton
            title="Staff dates"
            accessibleLabel="Download visible staff dates as CSV"
            csvOnly
            disabled={!allowed || !rows.length || dates.loading || Boolean(error)}
            header={['Employee', 'Type', 'Item', 'Due date', 'Days left', 'Status']}
            rows={() =>
              rows.map((date) => [
                date.employeeName,
                KINDS.find((k) => k.value === date.kind)?.label ?? date.kind,
                date.what,
                date.due,
                date.daysLeft,
                dueLabel(date.daysLeft, date.due).label,
              ])
            }
          />
          <RefreshButton
            loading={dates.loading}
            onClick={dates.reload}
            updatedAt={dates.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {allowed && (
          <ErpToolbar
            label="How far ahead"
            start={
              <Segments<Ahead>
                label="Look ahead"
                value={ahead}
                onChange={setAhead}
                options={AHEAD}
              />
            }
            end={
              <>
                <SearchField
                  label="Find a staff date"
                  placeholder="Employee, item or date"
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  className="w-52 max-w-full"
                />
                <select
                  aria-label="Date type"
                  className={cn(INPUT_CLS, 'w-auto max-w-full')}
                  value={kind}
                  onChange={(e) => setKind(e.target.value)}
                >
                  <option value="">All types</option>
                  {KINDS.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="When due"
                  className={cn(INPUT_CLS, 'w-auto max-w-full')}
                  value={when}
                  onChange={(e) => setWhen(e.target.value)}
                >
                  <option value="">All dates</option>
                  {WHEN.map((item) => (
                    <option key={item.value} value={item.value}>
                      {item.label}
                    </option>
                  ))}
                </select>
                {(query || kind || when) && (
                  <Btn variant="quiet" onClick={clearFilters}>
                    Clear filters
                  </Btn>
                )}
              </>
            }
          />
        )}
        {dates.data && error && (
          <RefreshFailed quiet what="the dates that come up" error={error} onRetry={dates.reload} />
        )}
        {!allowed ? (
          <EmptyState title="You need document approval access to view staff dates." />
        ) : error && !dates.data ? (
          <LoadFailed
            title="Could not load the dates that come up."
            error={error}
            onRetry={dates.reload}
          />
        ) : !dates.data ? (
          <div role="status" aria-label="Loading the dates that come up">
            <ListSkeleton />
          </div>
        ) : dates.data.length === 0 ? (
          <EmptyState
            icon={<CalendarCheck2Icon />}
            title="Nothing runs out"
            hint="Add staff documents and contracts with their dates, and they show here before they run out."
          />
        ) : rows.length === 0 ? (
          <EmptyState
            title="No matching staff dates"
            hint="Try another employee, date type or due window."
          />
        ) : (
          <>
            {rows.length !== dates.data.length && (
              <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
                {showingOf(rows.length, dates.data.length, 'date')}
              </p>
            )}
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
