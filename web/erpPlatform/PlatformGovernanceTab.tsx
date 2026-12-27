import { useEffect, useState } from 'react';
import { DownloadIcon, RefreshCwIcon } from 'lucide-react';
import { Btn, Chip, INPUT_CLS, Sheet } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { formatDateTime } from '@erp/kit/format';
import {
  fetchPlatformAccessRows,
  fetchPlatformAuditLogs,
  fetchPlatformTenants,
  type PlatformAuditLogRow,
} from './api/platformApi';
import { listPlatformEntities } from './api/client';
import { PlatformCollection } from './PlatformCollection';
import { PlatformResults, PlatformReadNotice } from './PlatformResults';
import { usePlatformRead } from './usePlatformRead';
import { downloadBlob } from '@/lib/utils/downloadBlob';
import { useErpPlatformIsOwner } from './access';
import { auditColumns } from './auditColumns';
import { DirectoryTrigger, ErpPanel, Segments } from './ui';

type SubView = 'audit' | 'security' | 'rbac' | 'entities';

const EXPLORER_ENTITIES = [
  'Tenant',
  'User',
  'Role',
  'UserRole',
  'Company',
  'Product',
  'Customer',
  'Sale',
  'Invoice',
  'AuditLog',
  'Webhook',
  'Workflow',
] as const;

const FLAGGED_ACTIONS = new Set([
  'login_failure',
  'login_mfa_failed',
  'password_change_failed',
  'password_reset_failed',
  'permission_denied',
  'mfa_disabled',
  'tenant_suspended',
  'tenant_deleted',
]);

const auditTone = (action: string) => (FLAGGED_ACTIONS.has(action) ? 'warn' : 'default');

type AccessRow = Awaited<ReturnType<typeof fetchPlatformAccessRows>>[number];

const ACCESS_COLUMNS: readonly DataTableColumn<AccessRow>[] = [
  {
    key: 'id',
    header: 'ID',
    wrap: true,
    render: (row) => <span className="font-mono">{row.id}</span>,
  },
  {
    key: 'name',
    header: 'Name or role',
    wrap: true,
    render: (row) => (
      <span className="font-medium text-ink">{String(row.name || row.role_type || '—')}</span>
    ),
  },
  {
    key: 'tenant',
    header: 'Tenant',
    wrap: true,
    render: (row) => <span className="font-mono">{row.tenant_id || 'Platform'}</span>,
  },
  {
    key: 'active',
    header: 'Status',
    render: (row) => (
      <Chip tone={row.is_active === false ? 'muted' : 'good'}>
        {row.is_active === false ? 'Inactive' : 'Active'}
      </Chip>
    ),
  },
];

const recordName = (row: Record<string, unknown>) =>
  String(
    row['name'] ??
      row['title'] ??
      row['email'] ??
      row['invoice_number'] ??
      row['order_number'] ??
      'Record',
  );

export function PlatformGovernanceTab() {
  const [chosenView, setView] = useState<SubView>('audit');
  // Workspace records across tenants are the platform owner's to browse.
  const isOwner = useErpPlatformIsOwner();
  const view = chosenView === 'entities' && !isOwner ? 'audit' : chosenView;
  const showEntities = view === 'entities' && isOwner;
  const [log, setSelectedLog] = useState<PlatformAuditLogRow | null>(null);
  const [record, setSelectedRecord] = useState<Record<string, unknown> | null>(null);
  const [rbacEntity, setRbacEntity] = useState<'Role' | 'UserRole'>('Role');
  const [entityName, setEntityName] = useState<string>('Tenant');
  const [scopeTenantId, setScopeTenantId] = useState<string>('');

  const auditLogs = usePlatformRead(
    view === 'audit' || view === 'security' ? 'platform:audit-logs' : null,
    (signal) => fetchPlatformAuditLogs({ limit: 200 }, signal),
  );

  const accessRows = usePlatformRead(
    view === 'rbac' ? `platform:access:${rbacEntity}` : null,
    (signal) => fetchPlatformAccessRows(rbacEntity, 200, signal),
  );

  const tenants = usePlatformRead(showEntities ? 'platform:governance:tenants' : null, (signal) =>
    fetchPlatformTenants(signal),
  );

  const entityRows = usePlatformRead(
    showEntities ? `platform:entity:${entityName}:${scopeTenantId}` : null,
    (signal) =>
      listPlatformEntities(entityName, { size: 50, signal }, scopeTenantId.trim() || undefined),
  );

  const inAuditView = view === 'audit' || view === 'security';
  const matchedLog =
    inAuditView && log
      ? auditLogs.data?.find((item) => String(item.id) === String(log.id))
      : undefined;
  const selectedLog = inAuditView && log ? (matchedLog ?? (auditLogs.loading ? log : null)) : null;

  const matchedRecord =
    showEntities && record
      ? entityRows.data?.items.find((item) =>
          record['id'] !== undefined && record['id'] !== null
            ? String(item['id']) === String(record['id'])
            : item === record,
        )
      : undefined;
  const selectedRecord =
    showEntities && record ? (matchedRecord ?? (entityRows.loading ? record : null)) : null;

  useEffect(() => {
    if (matchedRecord && matchedRecord !== record) {
      setSelectedRecord(matchedRecord);
    } else if (record && (!showEntities || (!entityRows.loading && !selectedRecord))) {
      setSelectedRecord(null);
    }
    if (matchedLog && matchedLog !== log) {
      setSelectedLog(matchedLog);
    } else if (log && (!inAuditView || (!auditLogs.loading && !selectedLog))) {
      setSelectedLog(null);
    }
    if (!isOwner && chosenView === 'entities') {
      setScopeTenantId('');
      setView('audit');
    }
  }, [
    record,
    matchedRecord,
    selectedRecord,
    showEntities,
    entityRows.loading,
    log,
    matchedLog,
    selectedLog,
    inAuditView,
    auditLogs.loading,
    isOwner,
    chosenView,
  ]);

  const exportEntitiesJson = () => {
    if (!showEntities || !entityRows.data?.items.length) return;
    const items = entityRows.data?.items ?? [];
    downloadBlob(
      `platform-${entityName.toLowerCase()}-export.json`,
      new Blob([JSON.stringify(items, null, 2)], { type: 'application/json' }),
    );
  };

  const entityColumns: readonly DataTableColumn<Record<string, unknown>>[] = [
    {
      key: 'id',
      header: 'ID',
      wrap: true,
      render: (row) => <span className="font-mono">{String(row['id'] ?? '—')}</span>,
    },
    {
      key: 'summary',
      header: 'Summary',
      wrap: true,
      render: (row) => (
        <DirectoryTrigger onOpen={() => setSelectedRecord(row)}>{recordName(row)}</DirectoryTrigger>
      ),
    },
    {
      key: 'tenant',
      header: 'Tenant',
      wrap: true,
      render: (row) => (
        <span className="font-mono">
          {String(row['tenant_id'] ?? (scopeTenantId || 'Platform'))}
        </span>
      ),
    },
    {
      key: 'updated',
      header: 'Updated',
      render: (row) => formatDateTime(row['updated_at']) || '—',
    },
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Segments
          value={view}
          onChange={setView}
          options={[
            { value: 'audit', label: 'Audit logs' },
            { value: 'security', label: 'Security alerts' },
            { value: 'rbac', label: 'Roles and access' },
            ...(isOwner ? [{ value: 'entities' as const, label: 'Cross-tenant records' }] : []),
          ]}
          label="Governance views"
        />
      </div>

      {(view === 'audit' || view === 'security') && (
        <PlatformCollection
          key={view}
          title={view === 'security' ? 'Flagged security events' : 'Platform audit trail'}
          read={auditLogs}
          label="audit events"
          rows={
            view === 'security'
              ? auditLogs.data?.filter((row) =>
                  FLAGGED_ACTIONS.has(
                    String(row.action ?? '')
                      .trim()
                      .toLowerCase(),
                  ),
                )
              : auditLogs.data
          }
          terms={(row) => [
            row.action,
            row.entity_name,
            row.entity_id,
            row.actor_email,
            row.tenant_id,
          ]}
          empty={view === 'security' ? 'No flagged security events' : 'No audit events'}
        >
          {(visibleLogs) => (
            <div className="erp-directory erp-directory--logs">
              <DataTable
                label="Audit events"
                columns={auditColumns(setSelectedLog, auditTone)}
                rows={visibleLogs}
                rowKey={(row) => row.id}
                empty={{ title: 'No audit events' }}
                onRowActivate={setSelectedLog}
              />
            </div>
          )}
        </PlatformCollection>
      )}

      {view === 'rbac' && (
        <PlatformCollection
          key={rbacEntity}
          read={accessRows}
          label="access rows"
          empty="No access rows found"
          terms={(row) => [row.name, row.id, row.role_type, row.tenant_id, row.member_id]}
          title="Cross-tenant roles and assignments"
          actions={
            <Segments
              value={rbacEntity}
              onChange={setRbacEntity}
              options={[
                { value: 'Role', label: 'Roles' },
                { value: 'UserRole', label: 'User roles' },
              ]}
              label="Access record type"
            />
          }
        >
          {(visible) => (
            <DataTable
              label="Access rows"
              columns={ACCESS_COLUMNS}
              rows={visible}
              rowKey={(row) => row.id}
              empty={{ title: 'No access rows found' }}
            />
          )}
        </PlatformCollection>
      )}

      {showEntities && (
        <ErpPanel
          title={`Cross-tenant records · ${entityName}`}
          actions={
            <div className="flex flex-wrap items-center gap-2">
              <select
                aria-label="Entity type"
                className={`${INPUT_CLS} erp-select h-8 w-40`}
                value={entityName}
                onChange={(e) => setEntityName(e.target.value)}
              >
                {EXPLORER_ENTITIES.map((name) => (
                  <option key={name} value={name}>
                    {name}
                  </option>
                ))}
              </select>
              <select
                aria-label="Tenant filter"
                className={`${INPUT_CLS} erp-select h-8 w-44`}
                value={scopeTenantId}
                onChange={(e) => setScopeTenantId(e.target.value)}
              >
                <option value="">All tenants</option>
                {(tenants.data ?? []).map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name || t.id}
                  </option>
                ))}
              </select>
              <Btn
                size="xs"
                variant="quiet"
                icon={<RefreshCwIcon className="size-3" />}
                loading={entityRows.loading}
                onClick={entityRows.reload}
              >
                Refresh
              </Btn>
              <Btn
                size="xs"
                title="Export the loaded records"
                variant="ghost"
                icon={<DownloadIcon className="size-3" />}
                disabled={(entityRows.data?.items ?? []).length === 0}
                onClick={exportEntitiesJson}
              >
                Export JSON
              </Btn>
            </div>
          }
        >
          {tenants.error && <PlatformReadNotice read={tenants} label="tenant filters" />}
          <PlatformResults
            key={JSON.stringify([entityName, scopeTenantId])}
            read={entityRows}
            rows={entityRows.data?.items ?? []}
            label="entity records"
            empty={`No ${entityName} records returned`}
          >
            {(visible) => (
              <div className="erp-directory erp-directory--entities">
                <DataTable
                  label="Entity records"
                  columns={entityColumns}
                  rows={visible}
                  rowKey={(row, index) => String(row['id'] ?? index)}
                  empty={{ title: 'No records returned' }}
                  onRowActivate={setSelectedRecord}
                />
              </div>
            )}
          </PlatformResults>
        </ErpPanel>
      )}

      <Sheet
        open={selectedLog !== null || selectedRecord !== null}
        onClose={() => {
          setSelectedLog(null);
          setSelectedRecord(null);
        }}
        title={
          selectedLog
            ? (selectedLog.action ?? 'Audit event')
            : String(selectedRecord?.['name'] ?? selectedRecord?.['id'] ?? entityName)
        }
        subtitle={selectedLog ? selectedLog.id : String(selectedRecord?.['id'] ?? '')}
      >
        {(selectedLog || selectedRecord) && (
          <div className="erp-platform-details space-y-3">
            <pre
              aria-label="Record details"
              tabIndex={0}
              className="max-h-[55dvh] whitespace-pre-wrap overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-3 font-mono text-xs text-ink2"
            >
              {JSON.stringify(selectedLog ?? selectedRecord, null, 2)}
            </pre>
            <div className="flex justify-end">
              <Btn
                size="sm"
                variant="ghost"
                onClick={() => {
                  setSelectedLog(null);
                  setSelectedRecord(null);
                }}
              >
                Close
              </Btn>
            </div>
          </div>
        )}
      </Sheet>
    </div>
  );
}
