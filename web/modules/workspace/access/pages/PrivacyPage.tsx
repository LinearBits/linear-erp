import { useState } from 'react';
import { Settings2Icon, UserRoundXIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { formatCount, showingOf } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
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
  const can = useErpCan();
  const canCreate = can('privacyrequest:create');
  const [filter, setFilter] = useQueryParam<Filter>('status', 'open', { allowed: FILTER_VALUES });
  const [openId, setOpenId] = useQueryParam('request', '');
  const [forPerson, setForPerson] = useQueryParam('for', '');
  const [page, setPage] = usePageParam();
  const [adding, setAdding] = useState(false);
  const [settings, setSettings] = useState(false);

  const list = useErpResource(`${PRIVACY_KEY}list:${filter}:${page}`, (signal) =>
    listPrivacyRequests(filter === 'all' ? '' : filter, page, signal),
  );
  const rows = list.data?.requests ?? [];
  const total = list.data?.total ?? 0;
  const overdue = list.data?.overdue ?? 0;
  const open = (row: PrivacyRequest) => setOpenId(row.id, { push: true });
  const cursor = useListCursor(rows, (row) => row.id, { onOpen: open });
  const person = personFrom(forPerson);
  const newOpen = canCreate && (adding || person !== null);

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
            <Segments
              label="Privacy requests"
              options={FILTERS}
              value={filter}
              onChange={(value) => setFilter(value, { push: true, resets: ['page'] })}
            />
          }
          end={
            <>
              <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
                {list.data
                  ? `${showingOf(rows.length, total, 'request')}${overdue > 0 ? ` · ${formatCount(overdue)} overdue` : ''}`
                  : ''}
              </p>
              {canCreate && <NewButton noun="request" onClick={() => setAdding(true)} />}
            </>
          }
        />
        {list.error && (
          <LoadFailed
            title="Privacy requests could not load"
            error={list.error}
            onRetry={list.reload}
          />
        )}
        {(list.data || !list.error) && (
          <div className="erp-stacked-records">
            <DataTable
              label="Privacy requests"
              columns={COLUMNS}
              rows={rows}
              rowKey={(row) => row.id}
              loading={list.loading}
              failed={Boolean(list.error)}
              onRowActivate={open}
              activeKey={cursor.activeKey}
              empty={{
                icon: <UserRoundXIcon />,
                title: filter === 'open' ? 'Nothing to answer' : 'No privacy requests to show here',
                hint: 'Record one when a customer or a former employee writes, calls or asks in person.',
              }}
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
