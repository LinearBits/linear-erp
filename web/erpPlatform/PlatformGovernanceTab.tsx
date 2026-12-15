import { useMemo, useState } from 'react';
import { Download, FileText, ShieldAlert, ShieldCheck, Table2 } from 'lucide-react';
import { Btn, Chip, EmptyState, INPUT_CLS, Notice, Skeleton, TextInput } from '@linearbits/sdk/ui';
import {
  fetchPlatformAccessRows,
  fetchPlatformAuditLogs,
  fetchPlatformTenants,
  type PlatformAuditLogRow,
} from './api/platformApi';
import { listPlatformEntities } from './api/client';
import { useErpResource } from './api/useErpResource';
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
  const [view, setView] = useState<SubView>('audit');
  // Workspace records across tenants are the platform owner's to browse.
  const isOwner = useErpPlatformIsOwner();
  const showEntities = view === 'entities' && isOwner;
  const [query, setQuery] = useState('');
  const [selectedLog, setSelectedLog] = useState<PlatformAuditLogRow | null>(null);
  const [selectedRecord, setSelectedRecord] = useState<Record<string, unknown> | null>(null);
  const [rbacEntity, setRbacEntity] = useState<'Role' | 'UserRole'>('Role');
  const [entityName, setEntityName] = useState<string>('Tenant');
  const [scopeTenantId, setScopeTenantId] = useState<string>('');

  const auditLogs = useErpResource(
    view === 'audit' || view === 'security' ? 'platform:audit-logs' : null,
    (signal) => fetchPlatformAuditLogs({ limit: 200 }, signal),
    { unscoped: true },
  );

  const accessRows = useErpResource(
    view === 'rbac' ? `platform:access:${rbacEntity}` : null,
    (signal) => fetchPlatformAccessRows(rbacEntity, 200, signal),
    { unscoped: true },
  );

  const tenants = useErpResource(
    showEntities ? 'platform:governance:tenants' : null,
    (signal) => fetchPlatformTenants(signal),
    { unscoped: true },
  );

  const entityRows = useErpResource(
    showEntities ? `platform:entity:${entityName}:${scopeTenantId}` : null,
    (signal) =>
      listPlatformEntities(entityName, { size: 50, signal }, scopeTenantId.trim() || undefined),
    { unscoped: true },
  );

  const exportEntitiesJson = () => {
    const items = entityRows.data?.items ?? [];
    downloadBlob(
      `platform-${entityName.toLowerCase()}-export.json`,
      new Blob([JSON.stringify(items, null, 2)], { type: 'application/json' }),
    );
  };

  const visibleLogs = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (auditLogs.data ?? []).filter((row) => {
      const action = String(row.action ?? '')
        .trim()
        .toLowerCase();
      if (view === 'security' && !FLAGGED_ACTIONS.has(action)) return false;
      if (!q) return true;
      return [row.action, row.entity_name, row.entity_id, row.actor_email, row.tenant_id].some(
        (v) =>
          String(v ?? '')
            .toLowerCase()
            .includes(q),
      );
    });
  }, [auditLogs.data, view, query]);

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
        {(view === 'audit' || view === 'security') && (
          <TextInput
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Filter action, entity, tenant…"
            className="h-8 w-60"
          />
        )}
      </div>

      {(view === 'audit' || view === 'security') && (
        <ErpPanel title={view === 'security' ? 'Flagged Security Events' : 'Platform Audit Trail'}>
          {auditLogs.error && (
            <Notice
              className="m-3"
              badge="Error"
              badgeTone="warning"
              title="Could not load audit logs"
              description={auditLogs.error}
            />
          )}
          {auditLogs.loading && !auditLogs.data ? (
            <div className="space-y-2 p-4">
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
            </div>
          ) : visibleLogs.length === 0 ? (
            <EmptyState
              icon={view === 'security' ? <ShieldAlert /> : <FileText />}
              title={view === 'security' ? 'No flagged security events' : 'No audit events'}
            />
          ) : (
            <div className="max-h-[34rem] overflow-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                  <tr>
                    <th className="px-3 py-2">When</th>
                    <th className="px-3 py-2">Action</th>
                    <th className="px-3 py-2">Entity</th>
                    <th className="px-3 py-2">Actor</th>
                    <th className="px-3 py-2">Tenant</th>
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
                          <Chip tone={flagged ? 'warn' : 'default'}>{action}</Chip>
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
        </ErpPanel>
      )}

      {view === 'rbac' && (
        <ErpPanel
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
          {accessRows.error && (
            <Notice
              className="m-3"
              badge="Error"
              badgeTone="warning"
              title="Could not load access rows"
              description={accessRows.error}
            />
          )}
          {(accessRows.data ?? []).length === 0 && !accessRows.loading ? (
            <EmptyState icon={<ShieldCheck />} title="No access rows found" />
          ) : (
            <div className="max-h-[34rem] overflow-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                  <tr>
                    <th className="px-3 py-2">ID</th>
                    <th className="px-3 py-2">Name / Role</th>
                    <th className="px-3 py-2">Tenant</th>
                    <th className="px-3 py-2">Active</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {(accessRows.data ?? []).map((row) => (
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
        </ErpPanel>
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
                variant="ghost"
                icon={<Download className="size-3" />}
                disabled={(entityRows.data?.items ?? []).length === 0}
                onClick={exportEntitiesJson}
              >
                Export JSON
              </Btn>
            </div>
          }
        >
          {entityRows.error && (
            <Notice
              className="m-3"
              badge="Error"
              badgeTone="warning"
              title="Could not query entity records"
              description={entityRows.error}
            />
          )}
          {entityRows.loading && !entityRows.data ? (
            <div className="space-y-2 p-4">
              <Skeleton className="h-8 w-full" />
              <Skeleton className="h-8 w-full" />
            </div>
          ) : (entityRows.data?.items ?? []).length === 0 ? (
            <EmptyState icon={<Table2 />} title={`No ${entityName} records returned`} />
          ) : (
            <div className="max-h-[34rem] overflow-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                  <tr>
                    <th className="px-3 py-2">ID</th>
                    <th className="px-3 py-2">Summary</th>
                    <th className="px-3 py-2">Tenant</th>
                    <th className="px-3 py-2">Updated</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {(entityRows.data?.items ?? []).map((row, idx) => (
                    <tr
                      key={String(row['id'] ?? idx)}
                      onClick={() => setSelectedRecord(row)}
                      className="cursor-pointer hover:bg-panel2/60"
                    >
                      <td className="px-3 py-2 font-mono text-ink3">{String(row['id'] ?? '—')}</td>
                      <td className="px-3 py-2 font-medium text-ink">
                        {String(
                          row['name'] ??
                            row['title'] ??
                            row['email'] ??
                            row['invoice_number'] ??
                            row['order_number'] ??
                            'Record',
                        )}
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
          <div className="space-y-3">
            <pre className="max-h-[28rem] overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-3 font-mono text-xs text-ink2">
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
