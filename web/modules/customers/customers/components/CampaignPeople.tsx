import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { UsersIcon } from 'lucide-react';
import { Chip, chromeText, cn, INPUT_CLS, Pager } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { LoadFailed } from '@erp/components/HubParts';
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
  counted = false,
}: {
  readonly campaignId: string;
  readonly counted?: boolean;
}) {
  const navigate = useNavigate();
  const [status, setStatus] = useState('');
  const [chosenRead, setRead] = useState('');
  const [page, setPage] = useState(0);
  const read = counted ? chosenRead : '';
  const people = useErpResource(peopleKey(campaignId, status, read, page), (signal) =>
    fetchPeople(campaignId, status, read, page * PAGE, PAGE, signal),
  );
  const total = people.data?.total ?? 0;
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
        </>
      }
    >
      {people.error && !people.data ? (
        <LoadFailed
          title="Could not load the people."
          error={people.error}
          onRetry={people.reload}
          bare
        />
      ) : (
        <>
          <DataTable
            label="People of the campaign"
            columns={columns}
            rows={people.data?.people ?? []}
            rowKey={(p) => p.customer.id}
            loading={people.loading && !people.data}
            failed={people.error !== null}
            onRowActivate={(p) => void navigate(profilePath(p.customer.id))}
            empty={{ icon: <UsersIcon />, title: 'Nobody here' }}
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
