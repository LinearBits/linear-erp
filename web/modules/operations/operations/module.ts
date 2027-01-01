import {
  ClipboardListIcon,
  FileDownIcon,
  InboxIcon,
  LayoutDashboardIcon,
  ListChecksIcon,
  UploadIcon,
} from 'lucide-react';
import { defineEntitySurface } from '@erp/kit/entity';
import { defineModule } from '@linearbits/sdk';
import { approvalsSurface } from './lib/approvals';
import { canStillUndo, IMPORT_STATUS_FIELD } from './lib/importMonitor';
import { moveImport } from './lib/importRun';

/**
 * Operations (linear-erp `domains/operations`): approval inbox, bulk CSV/JSON
 * import wizard + job history, and bulk entity exports.
 */
export default defineModule({
  id: 'operations',
  suite: 'analytics',
  title: 'Operations',
  description: 'Approval requests, CSV/JSON import wizard, import history, and bulk data exports.',
  icon: ClipboardListIcon,
  category: 'Operations',
  order: 10,
  backendModules: [],
  pages: [
    {
      path: '',
      title: 'Overview',
      permission: 'approvalworkflow:view',
      icon: LayoutDashboardIcon,
      load: () => import('./pages/OperationsHubPage'),
    },
    {
      path: 'inbox',
      title: 'Approvals inbox',
      permission: 'approvalworkflow:view',
      icon: InboxIcon,
      load: () => import('./pages/ApprovalsInboxPage'),
    },
    {
      path: 'import-wizard',
      title: 'Imports',
      permission: 'importhistory:view',
      icon: UploadIcon,
      load: () => import('./pages/ImportsHubPage'),
    },
    {
      path: 'import-monitor',
      title: 'Import monitor',
      icon: ListChecksIcon,
      nav: false,
      permission: 'importhistory:view',
      load: () => import('./pages/ImportMonitorPage'),
    },
    {
      path: 'export',
      title: 'Export data',
      permission: 'reports:view',
      icon: FileDownIcon,
      load: () => import('./pages/ExportCenterPage'),
    },
  ],
  entities: [
    approvalsSurface,
    defineEntitySurface({
      id: 'imports',
      entity: 'ImportHistory',
      title: 'Import history',
      noun: 'Import',
      description: 'Every file imported into the workspace, with how many rows made it in.',
      resource: 'importhistory',
      titleField: 'file_name',
      defaultSort: '-import_date',
      searchFields: ['file_name', 'entity_label'],
      fields: [
        { key: 'file_name', label: 'File', type: 'text', column: true },
        { key: 'entity_label', label: 'Imported into', type: 'text', column: true },
        { ...IMPORT_STATUS_FIELD, column: true },
        { key: 'successful_records', label: 'Imported', type: 'integer', column: true },
        { key: 'failed_records', label: 'Failed rows', type: 'integer', column: true },
        { key: 'import_date', label: 'Imported on', type: 'datetime', column: true },
        { key: 'total_records', label: 'Rows in file', type: 'integer', column: false },
        { key: 'import_type', label: 'Import type', type: 'text', column: false },
        { key: 'imported_by', label: 'Imported by', type: 'text', column: false },
        { key: 'started_at', label: 'Started', type: 'datetime', column: false },
        { key: 'completed_at', label: 'Finished', type: 'datetime', column: false },
        { key: 'undo_until', label: 'Can be undone until', type: 'datetime', column: false },
        { key: 'undone_records', label: 'Taken back', type: 'integer', column: false },
        { key: 'kept_records', label: 'Kept by the undo', type: 'integer', column: false },
        { key: 'error_log', label: 'Errors', type: 'longtext', column: false },
      ],
      actions: [
        {
          id: 'undo',
          label: 'Undo import',
          danger: true,
          permission: 'importhistory:delete',
          confirm:
            'The records it added are removed, and those it changed get their old values back. Any that were used or changed since stay as they are.',
          when: (record) => canStillUndo(record),
          whenFields: ['entity', 'status', 'undo_until', 'successful_records', 'undone_records'],
          unavailableReason: 'Only an import of the last 30 days can be undone.',
          run: (record) => moveImport('undoImport', String(record['id'])),
          done: 'The import is being undone.',
        },
      ],
    }),
  ],
});
