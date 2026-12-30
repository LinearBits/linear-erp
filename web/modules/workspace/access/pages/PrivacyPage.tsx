import { useState } from 'react';
import { Settings2Icon, UserRoundXIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { formatCount, showingOf } from '@erp/kit/format';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompanyId } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import {
  isOverdue,
  isPersonKind,
  KIND_LABEL,
  listPrivacyRequests,
  PERSON_LABEL,
  PRIVACY_KEY,
  PRIVACY_PAGE_SIZE,
  type PersonKind,
  type PrivacyRequest,
  type PrivacyStatus,
} from '../lib/privacy';
import { usePageParam } from '../lib/urlParams';
import { ListPager } from '../components/ListPager';
import { When } from '../components/When';
import { NewPrivacyRequestSheet } from './NewPrivacyRequestSheet';
import { PrivacyRequestSheet } from './PrivacyRequestSheet';
import { PrivacySettingsSheet } from './PrivacySettingsSheet';

type Filter = PrivacyStatus | 'all';

const FILTERS: readonly { readonly value: Filter; readonly label: string }[] = [
  { value: 'open', label: 'To answer' },
  { value: 'completed', label: 'Done' },
  { value: 'refused', label: 'Refused' },
  { value: 'all', label: 'All' },
];
const FILTER_VALUES = FILTERS.map((f) => f.value);

/** `customer:ID` or `employee:ID`, as the profile pages link here. */
function personFrom(value: string): { kind: PersonKind; id: string } | null {
  const [kind = '', ...rest] = value.split(':');
  const id = rest.join(':');
  return isPersonKind(kind) && id ? { kind, id } : null;
}

function StatusCell({ request }: { readonly request: PrivacyRequest }) {
  if (request.status === 'completed')
    return (
      <Chip tone="good" icon={null}>
        Done
      </Chip>
    );
  if (request.status === 'refused')
    return (
      <Chip tone="muted" icon={null}>
        Refused
      </Chip>
    );
  return isOverdue(request) ? (
    <Chip tone="bad" icon={null}>
      Overdue
    </Chip>
  ) : (
    <Chip tone="accent" icon={null}>
      To answer
    </Chip>
  );
}

const COLUMNS: DataTableColumn<PrivacyRequest>[] = [
  {
    key: 'person',
    header: 'Person',
    wrap: true,
    render: (row) => (
      <span className="flex flex-col">
        <span className="font-medium wrap-anywhere text-ink">{row.person_name || '—'}</span>
        <span className={cn(chromeText.xs, 'text-ink3')}>{PERSON_LABEL[row.person_kind]}</span>
      </span>
    ),
  },
  { key: 'kind', header: 'Asked for', render: (row) => KIND_LABEL[row.kind] },
  { key: 'received', header: 'Asked on', render: (row) => <When value={row.received_on} /> },
  { key: 'due', header: 'Answer by', render: (row) => <When value={row.due_on} /> },
  { key: 'status', header: 'Status', render: (row) => <StatusCell request={row} /> },
];

/**
 * Access → Privacy requests: customers and former employees who asked for a
 * copy of their data or for its erasure, and the company's rules for it.
 * `?request=` opens one; `?for=customer:ID` starts one for that person.
 */
export default function PrivacyPage() {
  const companyId = useErpCompanyId();
  return <PrivacyRequests key={companyId} />;
}

function PrivacyRequests() {
  const can = useErpCan();
  const canCreate = can('privacyrequest:create');
  const [filter, setFilter] = useQueryParam<Filter>('status', 'open', { allowed: FILTER_VALUES });
  const [openId, setOpenId] = useQueryParam('request', '');
  const [forPerson, setForPerson] = useQueryParam('for', '');
  const [page, setPage] = usePageParam();
  const [search, setSearch] = useState('');
  const [kind, setKind] = useQueryParam('kind', '', { allowed: ['export', 'erase'] });
  const [late, setLate] = useQueryParam('overdue', '', { allowed: ['1'] });
  const [adding, setAdding] = useState(false);
  const [settings, setSettings] = useState(false);

  const term = search.trim().toLowerCase();
  const overdueOnly = late === '1' && (filter === 'open' || filter === 'all');
  const filtered = Boolean(term || kind || overdueOnly);
  const status = overdueOnly ? 'open' : filter === 'all' ? '' : filter;
  const list = useReviewResource(
    `${PRIVACY_KEY}list:${status}:${filtered ? 'search' : page}`,
    (signal) => listPrivacyRequests(status, page, signal, filtered),
  );
  const error = list.lastError || list.error;
  const ready = !list.loading && !error;
  const matches = (list.data?.requests ?? []).filter(
    (row) =>
      (!kind || row.kind === kind) &&
      (!overdueOnly || isOverdue(row)) &&
      (!term ||
        row.person_name.toLowerCase().includes(term) ||
        row.id.toLowerCase().includes(term)),
  );
  const rows = filtered
    ? matches.slice((page - 1) * PRIVACY_PAGE_SIZE, page * PRIVACY_PAGE_SIZE)
    : matches;
  const total = filtered ? matches.length : (list.data?.total ?? 0);
  const overdue = list.data?.overdue ?? 0;
  const open = (row: PrivacyRequest) => {
    if (ready) setOpenId(row.id, { push: true });
  };
  const cursor = useListCursor(rows, (row) => row.id, { onOpen: open });
  const person = personFrom(forPerson);
  const newOpen = canCreate && ready && (adding || person !== null);
  const clearFilters = () => {
    setSearch('');
    setKind(null);
    setLate(null);
    setPage(1);
  };

  return (
    <ErpPage
      size="default"
      icon={UserRoundXIcon}
      eyebrow="People and access"
      title="Privacy requests"
      description="When a customer or a former employee asks for a copy of their data, or to have it erased, record it here and answer it in time."
      actions={
        <>
          <RefreshButton loading={list.loading} onClick={list.reload} updatedAt={list.updatedAt} />
          <Btn
            variant="quiet"
            icon={<Settings2Icon className="size-3.5" />}
            onClick={() => setSettings(true)}
          >
            Rules
          </Btn>
        </>
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Filter privacy requests"
          sticky
          start={
            <>
              <Segments
                label="Privacy requests"
                options={FILTERS}
                value={filter}
                onChange={(value) => setFilter(value, { push: true, resets: ['page', 'overdue'] })}
              />
              <SearchField
                label="Search privacy requests"
                placeholder="Person or request ID"
                value={search}
                onChange={(next) => {
                  setSearch(next);
                  setPage(1);
                }}
                className="w-52 max-w-full"
              />
              <select
                aria-label="Request type"
                value={kind}
                className={cn(INPUT_CLS, 'w-auto max-w-full')}
                onChange={(event) => {
                  const value = event.target.value;
                  setKind(value === 'export' || value === 'erase' ? value : null, {
                    resets: ['page'],
                  });
                }}
              >
                <option value="">All types</option>
                <option value="export">{KIND_LABEL.export}</option>
                <option value="erase">{KIND_LABEL.erase}</option>
              </select>
              {(filter === 'open' || filter === 'all') && (
                <ErpSwitch
                  label="Overdue only"
                  checked={overdueOnly}
                  onChange={(checked) => setLate(checked ? '1' : null, { resets: ['page'] })}
                />
              )}
            </>
          }
          end={
            <>
              <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                {list.data
                  ? `${showingOf(rows.length, total, 'request')}${!filtered && overdue > 0 ? ` · ${formatCount(overdue)} overdue` : ''}`
                  : ''}
              </p>
              {canCreate && (
                <NewButton noun="request" disabled={!ready} onClick={() => setAdding(true)} />
              )}
            </>
          }
        />
        {list.data?.partial && (
          <p role="status" className={cn(chromeText.sm, 'text-warn')}>
            Search covers only the first {formatCount(list.data.requests.length)} of{' '}
            {formatCount(list.data.total)} requests in this status.
          </p>
        )}
        {error && (
          <LoadFailed title="Privacy requests could not load" error={error} onRetry={list.reload} />
        )}
        {(list.data || !error) && (
          <div className="erp-stacked-records">
            <DataTable
              label="Privacy requests"
              columns={COLUMNS}
              rows={rows}
              rowKey={(row) => row.id}
              loading={list.loading}
              failed={Boolean(error)}
              onRowActivate={open}
              activeKey={cursor.activeKey}
              empty={
                filtered
                  ? noMatchesEmpty({
                      query: '',
                      title: 'No matching requests',
                      onClear: clearFilters,
                    })
                  : {
                      icon: <UserRoundXIcon />,
                      title:
                        filter === 'open'
                          ? 'Nothing to answer'
                          : 'No privacy requests to show here',
                      hint: 'Record one when a customer or a former employee writes, calls or asks in person.',
                    }
              }
            />
          </div>
        )}
        <ListPager
          page={page}
          total={total}
          size={PRIVACY_PAGE_SIZE}
          label="Privacy request pages"
          onPageChange={setPage}
        />
      </ErpStack>

      {newOpen && (
        <NewPrivacyRequestSheet
          key={forPerson}
          person={person}
          onClose={() => {
            setAdding(false);
            setForPerson(null);
          }}
          onCreated={(request) => {
            setAdding(false);
            setOpenId(request.id, { resets: ['for'] });
          }}
        />
      )}
      {openId && !newOpen && (
        <PrivacyRequestSheet key={openId} id={openId} onClose={() => setOpenId(null)} />
      )}
      {settings && (
        <PrivacySettingsSheet
          canEdit={can('privacyrequest:configure')}
          onClose={() => setSettings(false)}
        />
      )}
    </ErpPage>
  );
}
