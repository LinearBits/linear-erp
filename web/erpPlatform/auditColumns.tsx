import { Chip } from '@linearbits/sdk/ui';
import type { DataTableColumn } from '@erp/components/DataTable';
import { Timestamp } from '@erp/components/Timestamp';
import type { PlatformAuditLogRow } from './api/platformApi';
import { DirectoryTrigger } from './ui';

/** Columns shared by the audit trail and the logs console. */
export function auditColumns(
  open: (row: PlatformAuditLogRow) => void,
  toneOf: (action: string) => 'good' | 'warn' | 'bad' | 'default',
): readonly DataTableColumn<PlatformAuditLogRow>[] {
  return [
    {
      key: 'when',
      header: 'When',
      render: (row) => (row.created_at ? <Timestamp value={row.created_at} seconds /> : '—'),
    },
    {
      key: 'action',
      header: 'Action',
      wrap: true,
      render: (row) => {
        const action = String(row.action ?? 'event');
        return (
          <DirectoryTrigger label={`Inspect ${action} ${row.id}`} onOpen={() => open(row)}>
            <Chip tone={toneOf(action.toLowerCase())}>{action}</Chip>
          </DirectoryTrigger>
        );
      },
    },
    {
      key: 'entity',
      header: 'Entity',
      wrap: true,
      render: (row) => [row.entity_name, row.entity_id].filter(Boolean).join(' · ') || '—',
    },
    {
      key: 'actor',
      header: 'Actor',
      wrap: true,
      render: (row) => row.actor_email || row.user_id || 'System',
    },
    {
      key: 'tenant',
      header: 'Tenant',
      wrap: true,
      render: (row) => <span className="font-mono">{row.tenant_id || 'Platform'}</span>,
    },
  ];
}
