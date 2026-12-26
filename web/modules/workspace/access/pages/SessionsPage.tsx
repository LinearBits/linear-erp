import { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { MonitorSmartphoneIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { showingOf } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { personPath } from '../lib/assignments';
import { deviceLabel, errorText } from '../lib/format';
import { usePageParam } from '../lib/urlParams';
import { useErpAuthMode } from '../lib/authMode';
import { LinearBitsSignInPanel } from '../components/LinearBitsSignInPanel';
import { ListPager } from '../components/ListPager';
import { When } from '../components/When';
import type { SessionRow as MemberSession } from './PersonPanels';

const PAGE_SIZE = 25;
const STATUSES = [
  { value: 'active', label: 'Signed in' },
  { value: 'expired', label: 'Ended' },
  { value: 'all', label: 'All' },
] as const;
type SessionStatus = (typeof STATUSES)[number]['value'];
const STATUS_VALUES = STATUSES.map((s) => s.value);
const LIST_LABEL = 'Sessions';

interface SessionRow extends MemberSession {
  readonly owner_name?: string;
  readonly owner_email?: string;
}

interface SessionDirectory {
  readonly items?: readonly SessionRow[] | null;
  readonly matched?: number;
  readonly total?: number;
}

function ownerName(row: SessionRow): string {
  return row.owner_name || row.owner_email || '';
}

/**
 * Access → Sessions: who is signed in to this company, on what device, and a
 * way to sign a session out (`revokeUserSessions`, access_control:manage).
 * The state, search and page live in the URL (`?status=`, `?q=`, `?page=`).
 */
function WorkspaceSessionsPage() {
  const toast = useToast();
  const can = useErpCan();
  const navigate = useNavigate();
  const canRevoke = can('access_control:manage');
  const canPeople = can('users:view');
  const [status, setStatusParam] = useQueryParam<SessionStatus>('status', 'active', {
    allowed: STATUS_VALUES,
  });
  const [draft, setDraft, applied] = useQueryText('q', { resets: ['page'] });
  const q = applied.trim();
  const [page, setPage] = usePageParam();
  const [revoking, setRevoking] = useState<SessionRow | null>(null);
  const [busy, setBusy] = useState(false);

  const sessions = useErpResource(`access:sessions:${status}:${q}:${page - 1}`, (signal) =>
    callErpFunction<SessionDirectory | null>(
      'listCompanyUserSessions',
      { status, search: q, page, size: PAGE_SIZE },
      signal,
    ),
  );
  const rows = sessions.data?.items ?? [];
  const total = sessions.data?.matched ?? sessions.data?.total ?? rows.length;
  const rowKey = (row: SessionRow, i: number) => row.id ?? String(i);
  const openPerson = (row: SessionRow) => {
    if (row.owner_id) void navigate(personPath(row.owner_id));
  };
  const cursor = useListCursor(rows, rowKey, {
    onOpen: openPerson,
    enabled: canPeople,
  });
  const listRef = useRef<HTMLDivElement>(null);
  const rescue = useFocusRescue(listRef);
  const setStatus = (value: SessionStatus) =>
    setStatusParam(value, { push: true, resets: ['page'] });
  const clearSearch = () => {
    setDraft('');
    setStatusParam(null, { resets: ['page'] });
  };

  const revoke = async () => {
    const target = revoking;
    if (!target?.id) return;
    setBusy(true);
    try {
      await callErpFunction('revokeUserSessions', { session_ids: [target.id] });
      rescue();
      invalidateErpResources('access:sessions');
      toast.push(`${ownerName(target) || 'The session'} is signed out`, 'success');
      setRevoking(null);
    } catch (err) {
      toast.push(errorText(err, 'Could not sign out.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  const columns: DataTableColumn<SessionRow>[] = [
    {
      key: 'owner',
      header: 'Person',
      render: (row) => (
        <span className="flex flex-col">
          <span className="font-medium text-ink">{ownerName(row) || '—'}</span>
          {row.owner_name && row.owner_email && (
            <span className={cn(chromeText.xs, 'text-ink3')}>{row.owner_email}</span>
          )}
        </span>
      ),
    },
    { key: 'device', header: 'Device', render: deviceLabel },
    { key: 'ip', header: 'IP address', render: (row) => row.ip_address || '—' },
    {
      key: 'last',
      header: 'Last active',
      render: (row) => <When value={row.last_activity} show="relative" />,
    },
    {
      key: 'status',
      header: 'Status',
      render: (row) => (
        <Chip tone={row.active ? 'good' : 'muted'} icon={null}>
          {row.active ? 'Signed in' : 'Ended'}
        </Chip>
      ),
    },
    ...(canRevoke
      ? [
          {
            key: '__revoke',
            header: 'Sign out',
            headerHidden: true,
            align: 'right' as const,
            render: (row: SessionRow) =>
              row.active && row.id ? (
                <Btn
                  size="xs"
                  variant="danger"
                  aria-label={`Sign out ${ownerName(row) || 'this person'} on ${deviceLabel(row)}`}
                  onClick={() => setRevoking(row)}
                >
                  Sign out
                </Btn>
              ) : null,
          },
        ]
      : []),
  ];

  return (
    <ErpPage
      size="default"
      icon={MonitorSmartphoneIcon}
      eyebrow="People and access"
      title="Sessions"
      description="Who is signed in to this company, and on what device."
      actions={
        <RefreshButton
          loading={sessions.loading}
          onClick={sessions.reload}
          updatedAt={sessions.updatedAt}
        />
      }
    >
      <ErpStack tight>
        <ErpToolbar
          label="Filter sessions"
          sticky
          start={
            <>
              <Segments label="Sessions" options={STATUSES} value={status} onChange={setStatus} />
              <SearchField
                value={draft}
                onChange={setDraft}
                label="Search sessions"
                placeholder="Search by name, email, or IP"
                className="max-w-sm min-w-[12rem] flex-1"
                slashFocus
              />
            </>
          }
          end={
            <p className={cn(chromeText.xs, 'erp-num text-ink3')} aria-live="polite">
              {sessions.data ? showingOf(rows.length, total, 'session') : ''}
            </p>
          }
        />
        {sessions.error && (
          <LoadFailed
            title="Sessions could not load"
            error={sessions.error}
            onRetry={sessions.reload}
          />
        )}
        {(sessions.data || !sessions.error) && (
          <div ref={listRef} className="erp-stacked-records">
            <DataTable
              label={LIST_LABEL}
              columns={columns}
              rows={rows}
              rowKey={rowKey}
              loading={sessions.loading}
              failed={Boolean(sessions.error)}
              onRowActivate={canPeople ? openPerson : undefined}
              activeKey={cursor.activeKey}
              empty={
                q
                  ? noMatchesEmpty({
                      query: q,
                      onClear: clearSearch,
                      title: 'No session matches that search',
                    })
                  : status === 'active'
                    ? {
                        icon: <MonitorSmartphoneIcon />,
                        title: 'No sessions to show',
                        action: (
                          <Btn variant="quiet" onClick={() => setStatus('all')}>
                            Show every session
                          </Btn>
                        ),
                      }
                    : { icon: <MonitorSmartphoneIcon />, title: 'No sessions to show' }
              }
            />
          </div>
        )}
        <ListPager
          page={page}
          total={total}
          size={PAGE_SIZE}
          label="Session pages"
          onPageChange={setPage}
        />
      </ErpStack>
      <ConfirmDialog
        open={revoking !== null}
        title="Sign out this session?"
        body={`${(revoking && ownerName(revoking)) || 'This person'} is signed out on ${
          revoking ? deviceLabel(revoking) : 'this device'
        } and has to open the workspace again.`}
        confirmLabel="Sign out"
        busy={busy}
        onConfirm={() => void revoke()}
        onClose={() => setRevoking(null)}
      />
    </ErpPage>
  );
}

export default function SessionsPage() {
  const mode = useErpAuthMode();
  if (mode === 'workspace') return <WorkspaceSessionsPage />;
  return (
    <ErpPage
      size="default"
      icon={MonitorSmartphoneIcon}
      eyebrow="People and access"
      title="Sessions"
      description="Where people are signed in is part of their LinearBits account."
    >
      <ErpStack className="mx-auto w-full max-w-4xl">
        <LinearBitsSignInPanel />
      </ErpStack>
    </ErpPage>
  );
}
