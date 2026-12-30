import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { UsersIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS, Pager } from '@linearbits/sdk/ui';
import { useReviewResource } from '@erp/components/useReviewResource';
import { matchTerms } from '@erp/kit/termSearch';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import {
  fetchPeople,
  PERSON_STATUSES,
  peopleKey,
  READ_FILTERS,
  type CampaignPerson,
} from '../lib/campaigns';
import { profilePath } from '../lib/format';

const PAGE = 25;

const COLUMNS: readonly DataTableColumn<CampaignPerson>[] = [
  {
    key: 'name',
    header: 'Customer',
    render: ({ customer }) => (
      <span className="flex flex-col">
        <span className="font-medium text-ink">{customer.full_name || 'Customer'}</span>
        <span className={cn(chromeText.xs, 'text-ink3 break-all')}>{customer.email}</span>
      </span>
    ),
  },
  {
    key: 'status',
    header: 'Email',
    render: (p) => {
      const status = PERSON_STATUSES.find((s) => s.value === p.status);
      return (
        <span className="flex flex-col items-start gap-0.5">
          <Chip tone={status?.tone ?? 'muted'}>{status?.label ?? p.status}</Chip>
          {p.reason && <span className={cn(chromeText.xs, 'text-ink3')}>{p.reason}</span>}
        </span>
      );
    },
  },
  {
    key: 'when',
    header: 'When',
    render: (p) => (p.settled_at ? <Timestamp value={p.settled_at} /> : ''),
  },
];

const READ_COLUMNS: readonly DataTableColumn<CampaignPerson>[] = [
  {
    key: 'opened',
    header: 'Opened',
    render: (p) => (p.opened_at ? <Timestamp value={p.opened_at} /> : ''),
  },
  {
    key: 'clicked',
    header: 'Followed a link',
    render: (p) => (p.clicked_at ? <Timestamp value={p.clicked_at} /> : ''),
  },
];

/**
 * Who the campaign goes to and what became of their email. With `counted`,
 * also who opened it and who followed a link.
 */
export function CampaignPeople({
  campaignId,
  initialStatus = '',
  counted = false,
}: {
  readonly campaignId: string;
  readonly initialStatus?: string;
  readonly counted?: boolean;
}) {
  const navigate = useNavigate();
  const [status, setStatus] = useState(initialStatus);
  const [query, setQuery] = useState('');
  const [chosenRead, setRead] = useState('');
  const [page, setPage] = useState(0);
  const read = counted ? chosenRead : '';
  const people = useReviewResource(peopleKey(campaignId, status, read, page), (signal) =>
    fetchPeople(campaignId, status, read, page * PAGE, PAGE, signal),
  );
  const total = people.data?.total ?? 0;
  const matches = matchTerms(query);
  const visible = (people.data?.people ?? []).filter((person) =>
    matches(person.customer.full_name ?? '', person.customer.email ?? '', person.reason ?? ''),
  );
  const clear = () => {
    setQuery('');
    setStatus('');
    setRead('');
    setPage(0);
  };
  const columns = useMemo(
    () => (counted ? [...COLUMNS, ...READ_COLUMNS] : [...COLUMNS]),
    [counted],
  );
  return (
    <ErpSection
      title="People"
      icon={UsersIcon}
      count={people.data ? total : undefined}
      bodyClassName="p-2"
      actions={
        <>
          <SearchField
            label="Search people on this page"
            placeholder="Name, email or reason"
            value={query}
            onChange={setQuery}
          />
          <select
            aria-label="Show"
            className={cn(INPUT_CLS, 'erp-select w-auto')}
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setPage(0);
            }}
          >
            <option value="">Everyone</option>
            {PERSON_STATUSES.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
          {counted && (
            <select
              aria-label="Opened or not"
              className={cn(INPUT_CLS, 'erp-select w-auto')}
              value={read}
              onChange={(e) => {
                setRead(e.target.value);
                setPage(0);
              }}
            >
              <option value="">Opened or not</option>
              {READ_FILTERS.map((r) => (
                <option key={r.value} value={r.value}>
                  {r.label}
                </option>
              ))}
            </select>
          )}
          {(query || status || read) && (
            <Btn size="sm" variant="quiet" onClick={clear}>
              Clear people filters
            </Btn>
          )}
        </>
      }
    >
      {(people.error || people.lastError) && (
        <LoadFailed
          title={people.data ? 'Could not refresh the people.' : 'Could not load the people.'}
          error={people.lastError ?? people.error}
          onRetry={people.reload}
          bare
        />
      )}
      {(!people.error || people.data) && (
        <>
          <DataTable
            label="People of the campaign"
            columns={columns}
            rows={visible}
            rowKey={(p) => p.customer.id}
            loading={people.loading && !people.data}
            failed={people.error !== null}
            onRowActivate={(p) => void navigate(profilePath(p.customer.id))}
            empty={{
              icon: <UsersIcon />,
              title: query.trim() ? 'No matching people on this page' : 'Nobody here',
            }}
          />
          {total > PAGE && (
            <Pager
              className="border-t border-edge py-2"
              label="Pages of people"
              page={page}
              pageCount={Math.ceil(total / PAGE)}
              onPageChange={setPage}
            />
          )}
        </>
      )}
    </ErpSection>
  );
}
