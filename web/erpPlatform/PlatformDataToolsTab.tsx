import { useState } from 'react';
import { Database, Download, Package, Search } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { browsePlatformEntity, exportErpEntities, fetchPlatformTenants } from './api/platformApi';
import { useErpResource } from './api/useErpResource';
import { downloadBlob } from '@/lib/utils/downloadBlob';
import {
  isPlatformEntityName,
  manageControl,
  ownerControl,
  useErpPlatformCanManage,
  useErpPlatformIsOwner,
} from './access';
import { ErpPanel } from './ui';
import { packs as INDUSTRY_PACKS } from '@linearbits/industry-packs';

const COMMON_ENTITIES = [
  'Tenant',
  'Company',
  'User',
  'Role',
  'Product',
  'Customer',
  'Invoice',
  'Sale',
  'PurchaseOrder',
  'Employee',
  'JournalEntry',
  'Workflow',
  'DecisionTable',
  'ServerlessFunction',
  'SystemSetting',
];

export function PlatformDataToolsTab() {
  const toast = useToast();
  // The server counts a platform export as a write, so it needs manage access.
  const canManage = useErpPlatformCanManage();
  const isOwner = useErpPlatformIsOwner();
  const [entityName, setEntityName] = useState('Tenant');
  const [tenantId, setTenantId] = useState('');
  const [exportFormat, setExportFormat] = useState<'csv' | 'json'>('csv');
  const [exportBusy, setExportBusy] = useState(false);
  const [browseBusy, setBrowseBusy] = useState(false);
  const [rows, setRows] = useState<readonly Record<string, unknown>[]>([]);
  const [total, setTotal] = useState<number | null>(null);

  const tenants = useErpResource('platform:tenants', fetchPlatformTenants, { unscoped: true });

  const handleBrowse = async () => {
    if (!entityName.trim()) return;
    setBrowseBusy(true);
    try {
      const res = await browsePlatformEntity(
        entityName.trim(),
        1,
        25,
        undefined,
        tenantId || undefined,
      );
      setRows(res.items);
      setTotal(res.total);
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Entity query failed.', 'error');
    } finally {
      setBrowseBusy(false);
    }
  };

  const handleExport = async () => {
    if (!entityName.trim()) return;
    setExportBusy(true);
    try {
      const res = await exportErpEntities(
        {
          entity_name: entityName.trim(),
          format: exportFormat,
        },
        undefined,
        { tenantId: tenantId || undefined, platform: true },
      );
      downloadBlob(res.filename, new Blob([res.content], { type: res.mimeType }));
      toast.push(`Exported ${res.filename}.`, 'success');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Export failed.', 'error');
    } finally {
      setExportBusy(false);
    }
  };

  const columns = rows.length > 0 ? Object.keys(rows[0]!).slice(0, 6) : [];

  return (
    <div className="space-y-4">
      <div className="grid gap-4 lg:grid-cols-2">
        <ErpPanel title="Platform CRUD & Export Engine">
          <div className="flex flex-col gap-3 p-4">
            <div className="grid gap-3 sm:grid-cols-2">
              <Field label="Entity name" dense>
                <TextInput
                  list="platform-entities-datalist"
                  value={entityName}
                  onChange={(e) => setEntityName(e.target.value)}
                  placeholder="e.g. Tenant, Invoice, Sale"
                />
                <datalist id="platform-entities-datalist">
                  {COMMON_ENTITIES.map((e) => (
                    <option key={e} value={e} />
                  ))}
                </datalist>
              </Field>
              <Field label="Export format" dense>
                <select
                  className={INPUT_CLS}
                  value={exportFormat}
                  onChange={(e) => setExportFormat(e.target.value as 'csv' | 'json')}
                >
                  <option value="csv">CSV spreadsheet</option>
                  <option value="json">JSON document</option>
                </select>
              </Field>
            </div>
            <Field label="Target tenant (required for tenant-scoped entities & exports)" dense>
              <select
                className={INPUT_CLS}
                value={tenantId}
                onChange={(e) => setTenantId(e.target.value)}
              >
                <option value="">Platform / cross-tenant (global entities)</option>
                {(tenants.data ?? []).map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name} ({t.slug || t.code || t.id.slice(0, 8)})
                  </option>
                ))}
              </select>
            </Field>
            <div className="flex flex-wrap gap-2">
              <Btn
                size="sm"
                variant="primary"
                {...(isPlatformEntityName(entityName)
                  ? { disabled: browseBusy || !entityName.trim(), title: undefined }
                  : ownerControl(isOwner, browseBusy || !entityName.trim()))}
                icon={<Search className="size-3.5" />}
                onClick={() => void handleBrowse()}
              >
                {browseBusy ? 'Querying…' : 'Inspect records'}
              </Btn>
              <Btn
                size="sm"
                variant="quiet"
                {...(!canManage
                  ? manageControl(canManage)
                  : isPlatformEntityName(entityName)
                    ? manageControl(canManage, exportBusy || !entityName.trim())
                    : ownerControl(isOwner, exportBusy || !entityName.trim()))}
                icon={<Download className="size-3.5" />}
                onClick={() => void handleExport()}
              >
                {exportBusy ? 'Exporting…' : `Export ${exportFormat.toUpperCase()}`}
              </Btn>
            </div>
          </div>
        </ErpPanel>

        <ErpPanel title="Industry Packs Catalog">
          <p className={cn(chromeText.xs, 'px-4 pt-3 text-ink2')}>
            Company admins apply these from Templates → Industry packs.
          </p>
          <ul className="divide-y divide-edge">
            {INDUSTRY_PACKS.map((pack) => (
              <li key={pack.id} className="flex flex-col gap-1 px-4 py-3">
                <div className="flex items-center justify-between gap-2">
                  <span className={cn(chromeText.sm, 'font-semibold text-ink')}>
                    <Package aria-hidden="true" className="me-1.5 inline size-3.5 text-ink3" />
                    {pack.name}
                  </span>
                  <Chip tone="accent">
                    {pack.requiredModules.length} apps · {pack.bundleIds.length} bundles
                  </Chip>
                </div>
                <p className={cn(chromeText.xs, 'text-ink2')}>{pack.description}</p>
                <div className="mt-1 flex flex-wrap gap-1">
                  {pack.requiredModules.map((m) => (
                    <span
                      key={m}
                      className="rounded border border-edge bg-panel2 px-1.5 py-0.5 font-mono text-[10px] text-ink3"
                    >
                      {m}
                    </span>
                  ))}
                </div>
              </li>
            ))}
          </ul>
        </ErpPanel>
      </div>

      <ErpPanel
        title={
          total !== null
            ? `${entityName} records (${rows.length} of ${total})`
            : 'Entity inspector output'
        }
      >
        {rows.length === 0 ? (
          <EmptyState
            icon={<Database />}
            title="No records loaded yet"
            hint="Choose any registered entity above and click Inspect records to run an unscoped platform query."
          />
        ) : (
          <div
            className="overflow-x-auto"
            tabIndex={0}
            role="region"
            aria-label="Platform entity inspector table"
          >
            <table className="w-full text-left font-mono text-xs">
              <thead className="border-b border-edge bg-panel2 text-ink3 uppercase">
                <tr>
                  {columns.map((col) => (
                    <th key={col} scope="col" className="px-3 py-2">
                      {col}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {rows.map((row, idx) => (
                  <tr key={String(row['id'] ?? idx)} className="hover:bg-panel2/50">
                    {columns.map((col) => {
                      const val = row[col];
                      const display =
                        val === null || val === undefined
                          ? '—'
                          : typeof val === 'object'
                            ? JSON.stringify(val).slice(0, 60)
                            : String(val).slice(0, 60);
                      return (
                        <td key={col} className="max-w-xs truncate px-3 py-1.5 text-ink2">
                          {display}
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </ErpPanel>
    </div>
  );
}
