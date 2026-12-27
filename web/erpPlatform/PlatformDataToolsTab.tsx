import { useEffect, useRef, useState } from 'react';
import { DatabaseIcon, DownloadIcon, PackageIcon, SearchIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  Field,
  INPUT_CLS,
  Sheet,
  focusRing,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { browsePlatformEntity, exportErpEntities, fetchPlatformTenants } from './api/platformApi';
import { usePlatformRead } from './usePlatformRead';
import { PlatformReadNotice } from './PlatformResults';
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
  const tenants = usePlatformRead('platform:tenants', fetchPlatformTenants);
  const source = entityName.trim();
  const allowed =
    (isOwner || isPlatformEntityName(source)) &&
    !!source &&
    (!tenantId || !!tenants.data?.some((tenant) => tenant.id === tenantId));
  const scope = JSON.stringify([source, tenantId, allowed, canManage]);
  const [result, setResult] = useState<{
    scope: string;
    page: number;
    items: readonly Record<string, unknown>[];
    total: number;
  } | null>(null);
  const [failure, setFailure] = useState<{ scope: string; page: number; message: string } | null>(
    null,
  );
  const [selected, setSelected] = useState<number | null>(null);
  const browseRequest = useRef<AbortController | null>(null);
  const exportRequest = useRef<AbortController | null>(null);
  const active = result?.scope === scope && allowed ? result : null;
  const rows = active?.items ?? [];
  const total = active?.total ?? null;
  const inspected = selected === null ? undefined : rows[selected];
  const error = failure?.scope === scope ? failure.message : null;
  useEffect(() => {
    setResult(null);
    setSelected(null);
    setFailure(null);
    setBrowseBusy(false);
    setExportBusy(false);
    return () => {
      browseRequest.current?.abort();
      exportRequest.current?.abort();
    };
  }, [scope]);

  const handleBrowse = async (page = 1) => {
    if (!allowed || browseBusy) return;
    const request = new AbortController();
    browseRequest.current = request;
    setResult(null);
    setFailure(null);
    setSelected(null);
    setBrowseBusy(true);
    try {
      const res = await browsePlatformEntity(
        source,
        page,
        25,
        request.signal,
        tenantId || undefined,
      );
      if (!request.signal.aborted) setResult({ scope, page, items: res.items, total: res.total });
    } catch (err) {
      if (!request.signal.aborted)
        setFailure({
          scope,
          page,
          message: err instanceof Error ? err.message : 'Entity query failed.',
        });
    } finally {
      if (!request.signal.aborted) setBrowseBusy(false);
    }
  };

  const handleExport = async () => {
    if (!allowed || !canManage || exportBusy) return;
    const request = new AbortController();
    exportRequest.current = request;
    setExportBusy(true);
    try {
      const res = await exportErpEntities(
        { entity_name: source, format: exportFormat },
        request.signal,
        { tenantId: tenantId || undefined, platform: true },
      );
      if (request.signal.aborted) return;
      downloadBlob(res.filename, new Blob([res.content], { type: res.mimeType }));
      toast.push(`Exported ${res.filename}.`, 'success');
    } catch (err) {
      if (!request.signal.aborted)
        toast.push(err instanceof Error ? err.message : 'Export failed.', 'error');
    } finally {
      if (!request.signal.aborted) setExportBusy(false);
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
                  aria-label="Entity name"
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
                  disabled={exportBusy}
                  onChange={(e) => setExportFormat(e.target.value as 'csv' | 'json')}
                >
                  <option value="csv">CSV spreadsheet</option>
                  <option value="json">JSON document</option>
                </select>
              </Field>
            </div>
            {tenants.error && <PlatformReadNotice read={tenants} label="tenant filters" />}
            <Field label="Target tenant (required for tenant-scoped entities & exports)" dense>
              <select
                className={INPUT_CLS}
                aria-label="Target tenant"
                value={tenantId}
                onChange={(e) => setTenantId(e.target.value)}
              >
                <option value="">Platform / cross-tenant (global entities)</option>
                {tenantId && !tenants.data?.some((t) => t.id === tenantId) && (
                  <option value={tenantId} disabled>
                    Tenant unavailable
                  </option>
                )}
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
                  ? { disabled: browseBusy || !allowed, title: undefined }
                  : ownerControl(isOwner, browseBusy || !allowed))}
                icon={<SearchIcon className="size-3.5" />}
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
                    ? manageControl(canManage, exportBusy || !allowed)
                    : ownerControl(isOwner, exportBusy || !allowed))}
                icon={<DownloadIcon className="size-3.5" />}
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
                    <PackageIcon aria-hidden="true" className="me-1.5 inline size-3.5 text-ink3" />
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
        <PlatformReadNotice
          read={{
            loading: browseBusy,
            error,
            data: active || undefined,
            reload: () => void handleBrowse(failure?.page),
          }}
          label="entity records"
        />
        {browseBusy || error ? null : rows.length === 0 ? (
          <EmptyState
            icon={<DatabaseIcon />}
            title={active ? 'No records found' : 'No records loaded yet'}
            hint={
              active
                ? 'Try another entity or tenant.'
                : 'Choose an entity and tenant, then select Inspect records.'
            }
          />
        ) : (
          <div
            className="overflow-x-auto"
            tabIndex={0}
            role="region"
            aria-label="Platform entity inspector table"
          >
            <table
              aria-label="Entity records"
              className="erp-directory erp-directory--inspector w-full text-left font-mono text-xs"
            >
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
                  <tr
                    key={String(row['id'] ?? idx)}
                    className="cursor-pointer hover:bg-panel2/50"
                    onClick={() => setSelected(idx)}
                  >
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
                          {col === columns[0] ? (
                            <button
                              tabIndex={0}
                              type="button"
                              aria-haspopup="dialog"
                              aria-label={`Inspect record ${idx + 1}`}
                              className={cn(focusRing, 'erp-directory-trigger')}
                            >
                              {display}
                            </button>
                          ) : (
                            display
                          )}
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {active && (active.page > 1 || active.total > 25) && (
          <footer className="flex flex-wrap items-center justify-between gap-2 border-t border-edge px-3 py-2">
            <span role="status" className="text-xs text-ink2">
              Page {active.page} of {Math.max(1, Math.ceil(active.total / 25))}
            </span>
            <div className="flex items-center gap-2">
              <Btn
                size="sm"
                variant="quiet"
                disabled={active.page === 1}
                onClick={() => void handleBrowse(active.page - 1)}
              >
                Previous
              </Btn>
              <Btn
                size="sm"
                variant="quiet"
                disabled={active.page * 25 >= active.total}
                onClick={() => void handleBrowse(active.page + 1)}
              >
                Next
              </Btn>
            </div>
          </footer>
        )}
      </ErpPanel>
      <Sheet title={`${source} record`} open={!!inspected} onClose={() => setSelected(null)}>
        {inspected && (
          <div className="erp-platform-details">
            <dl className="erp-platform-fields">
              {Object.keys(inspected).map((column) => (
                <div key={column}>
                  <dt>{column}</dt>
                  <dd className="whitespace-pre-wrap">
                    {typeof inspected[column] === 'object'
                      ? JSON.stringify(inspected[column], null, 2)
                      : String(inspected[column] ?? '—')}
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        )}
      </Sheet>
    </div>
  );
}
