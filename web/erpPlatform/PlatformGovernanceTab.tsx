import { useEffect, useState } from 'react';
import { DownloadIcon, RefreshCwIcon } from 'lucide-react';
import { Btn, Chip, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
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
import { ErpPanel } from './ui';
import { Segments } from './ui';
import { Sheet } from '@linearbits/sdk/ui';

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

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <Segments
          value={view}
          onChange={setView}
          options={[
            { value: 'audit', label: 'Audit Logs' },
            { value: 'security', label: 'Security Alerts' },
            { value: 'rbac', label: 'RBAC Governance' },
            ...(isOwner ? [{ value: 'entities' as const, label: 'Cross-Tenant Entities' }] : []),
          ]}
          label="Governance views"
        />
      </div>

      {(view === 'audit' || view === 'security') && (
        <PlatformCollection
          key={view}
          title={view === 'security' ? 'Flagged Security Events' : 'Platform Audit Trail'}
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
            <div className="max-h-[34rem] overflow-auto">
              <table
                aria-label="Audit events"
                className="erp-directory erp-directory--logs w-full text-left text-xs"
              >
                <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                  <tr>
                    <th scope="col" className="px-3 py-2">
                      When
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Action
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Entity
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Actor
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Tenant
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {visibleLogs.map((row) => {
                    const action = String(row.action ?? '—');
                    const flagged = FLAGGED_ACTIONS.has(action.toLowerCase());
                    return (
                      <tr
                        key={row.id}
                        onClick={() => setSelectedLog(row)}
                        className="cursor-pointer hover:bg-panel2/60"
                      >
                        <td className="px-3 py-2 whitespace-nowrap text-ink3">
                          {row.created_at ? new Date(row.created_at).toLocaleString() : '—'}
                        </td>
                        <td className="px-3 py-2">
                          <button
                            tabIndex={0}
                            type="button"
                            aria-haspopup="dialog"
                            aria-label={`Inspect ${action} ${row.id}`}
                            className={cn(focusRing, 'erp-directory-trigger')}
                          >
                            <Chip tone={flagged ? 'warn' : 'default'}>{action}</Chip>
                          </button>
                        </td>
                        <td className="px-3 py-2 text-ink2">
                          {row.entity_name || '—'} {row.entity_id ? `· ${row.entity_id}` : ''}
                        </td>
                        <td className="px-3 py-2 text-ink2">
                          {row.actor_email || row.user_id || '—'}
                        </td>
                        <td className="px-3 py-2 font-mono text-ink3">
                          {row.tenant_id || 'platform'}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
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
          terms={(row) => [row.name, row.id, row.role_type, row.tenant_id, row.auth_user_id]}
          title="Cross-Tenant Roles & Assignments"
          actions={
            <Segments
              value={rbacEntity}
              onChange={setRbacEntity}
              options={[
                { value: 'Role', label: 'Roles' },
                { value: 'UserRole', label: 'User Roles' },
              ]}
              label="RBAC entity"
            />
          }
        >
          {(visible) => (
            <div className="max-h-[34rem] overflow-auto">
              <table
                aria-label="Access rows"
                className="erp-directory erp-directory--access w-full text-left text-xs"
              >
                <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                  <tr>
                    <th scope="col" className="px-3 py-2">
                      ID
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Name / Role
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Tenant
                    </th>
                    <th scope="col" className="px-3 py-2">
                      Active
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {visible.map((row) => (
                    <tr key={row.id} className="hover:bg-panel2/60">
                      <td className="px-3 py-2 font-mono text-ink3">{row.id}</td>
                      <td className="px-3 py-2 font-medium text-ink">
                        {String(row.name || row.role_type || '—')}
                      </td>
                      <td className="px-3 py-2 font-mono text-ink2">
                        {row.tenant_id || 'platform'}
                      </td>
                      <td className="px-3 py-2">
                        <Chip tone={row.is_active === false ? 'muted' : 'good'}>
                          {row.is_active === false ? 'Inactive' : 'Active'}
                        </Chip>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </PlatformCollection>
      )}

      {showEntities && (
        <ErpPanel
          title={`Cross-Tenant Entity Explorer · ${entityName}`}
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
                <option value="">All tenants (unscoped)</option>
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
              <div className="max-h-[34rem] overflow-auto">
                <table
                  aria-label="Entity records"
                  className="erp-directory erp-directory--entities w-full text-left text-xs"
                >
                  <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                    <tr>
                      <th scope="col" className="px-3 py-2">
                        ID
                      </th>
                      <th scope="col" className="px-3 py-2">
                        Summary
                      </th>
                      <th scope="col" className="px-3 py-2">
                        Tenant
                      </th>
                      <th scope="col" className="px-3 py-2">
                        Updated
                      </th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-edge">
                    {visible.map((row, idx) => (
                      <tr
                        key={String(row['id'] ?? idx)}
                        onClick={() => setSelectedRecord(row)}
                        className="cursor-pointer hover:bg-panel2/60"
                      >
                        <td className="px-3 py-2 font-mono text-ink3">
                          {String(row['id'] ?? '—')}
                        </td>
                        <td className="px-3 py-2 font-medium text-ink">
                          <button
                            tabIndex={0}
                            type="button"
                            aria-haspopup="dialog"
                            className={cn(focusRing, 'erp-directory-trigger')}
                          >
                            {String(
                              row['name'] ??
                                row['title'] ??
                                row['email'] ??
                                row['invoice_number'] ??
                                row['order_number'] ??
                                'Record',
                            )}
                          </button>
                        </td>
                        <td className="px-3 py-2 font-mono text-ink2">
                          {String(row['tenant_id'] ?? (scopeTenantId || 'platform'))}
                        </td>
                        <td className="px-3 py-2 text-ink3">
                          {row['updated_at']
                            ? new Date(String(row['updated_at'])).toLocaleString()
                            : '—'}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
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
            ? (selectedLog.action ?? 'Audit Event')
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
