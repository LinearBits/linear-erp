import Papa from 'papaparse';
import { useMemo, useRef, useState, type ChangeEvent } from 'react';
import {
  CheckCircle2Icon,
  DownloadIcon,
  FileSpreadsheetIcon,
  PlayIcon,
  UploadIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Notice,
  TextArea,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { readCsvFile } from '@erp/kit/csvBytes';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useCustomFields } from '@erp/hooks/useRoleView';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import {
  autoMapProductHeaders,
  buildProductImportItems,
  locationStockColumnOf,
  parseCsvTable,
  parseXlsxTable,
  PRODUCT_TEMPLATE_CSV,
  productImportFields,
  productTemplateCsv,
  unreadableCells,
  type ProductImportFieldKey,
  type ProductImportItemPayload,
  type ProductImportResult,
  type ProductImportRowOutcome,
} from '../lib/productImport';
import { IMPORT_BATCH, IMPORT_TIMEOUT_MS, runProductImport } from '../lib/productImportRun';

function downloadTemplate(csv: string) {
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = 'linear-erp-products-template.csv';
  a.click();
  URL.revokeObjectURL(url);
}

const ROW_ACTIONS: Readonly<Record<ProductImportRowOutcome['action'], string>> = {
  create: 'New',
  update: 'Update',
  skip: 'Skipped',
  error: 'Error',
};

/**
 * `/erp/catalog/import`: bulk CSV & Excel (.xlsx) product uploader with
 * interactive column mapping, dry-run validation preview, SKU upsert,
 * category auto-creation, and per-location opening stock.
 */
export default function ProductImportPage() {
  const toast = useToast();
  const shown = useCustomFields('Product');
  const own = useMemo(() => shown.filter((field) => !field.readOnly), [shown]);
  const fileRef = useRef<HTMLInputElement>(null);
  const [sourceName, setSourceName] = useState('');
  const [csvText, setCsvText] = useState('');
  const [headers, setHeaders] = useState<readonly string[]>([]);
  const [rows, setRows] = useState<readonly (readonly string[])[]>([]);
  const [mapping, setMapping] = useState<ProductImportFieldKey[]>([]);
  const [mode, setMode] = useState<'upsert' | 'create_only'>('upsert');
  const [defaultWarehouseId, setDefaultWarehouseId] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<ProductImportResult | null>(null);
  const [done, setDone] = useState(0);
  /** The keys of requests no answer came back for: sent again, they must not run twice. */
  const unanswered = useRef(new Map<string, string>());

  const warehouses = useErpResource('entity:Warehouse:product-import', (signal) =>
    listEntities('Warehouse', { size: 100, sort: 'name', fields: ['id', 'name', 'code'], signal }),
  );
  const warehouseList = warehouses.data?.items ?? [];

  const applyTable = (
    nextHeaders: readonly string[],
    nextRows: readonly (readonly string[])[],
    label: string,
  ) => {
    setHeaders(nextHeaders);
    setRows(nextRows);
    if (nextHeaders.join('\n') !== headers.join('\n')) {
      setMapping(autoMapProductHeaders(nextHeaders, own));
    }
    setSourceName(label);
    setResult(null);
  };

  const handleFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      if (/\.xlsx$/i.test(file.name)) {
        const buf = await file.arrayBuffer();
        const parsed = await parseXlsxTable(buf);
        applyTable(parsed.headers, parsed.rows, file.name);
      } else {
        const text = await readCsvFile(file);
        setCsvText(text);
        const parsed = parseCsvTable(text);
        applyTable(parsed.headers, parsed.rows, file.name);
      }
      toast.push(`Loaded ${file.name}`, 'success');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Could not parse file.', 'error');
    } finally {
      e.target.value = '';
    }
  };

  const handlePasteChange = (nextText: string) => {
    setCsvText(nextText);
    const parsed = parseCsvTable(nextText);
    applyTable(parsed.headers, parsed.rows, nextText.trim() ? 'Pasted CSV' : '');
  };

  const items = useMemo(
    () => (headers.length > 0 ? buildProductImportItems(headers, rows, mapping, own) : []),
    [headers, rows, mapping, own],
  );
  const hasNameColumn = mapping.includes('name');
  const unreadable = useMemo(
    () => unreadableCells(headers, rows, mapping, own),
    [headers, rows, mapping, own],
  );

  const send = async (dryRun: boolean, products: readonly ProductImportItemPayload[]) => {
    const payload = {
      mode,
      dry_run: dryRun,
      ...(defaultWarehouseId ? { default_warehouse_id: defaultWarehouseId } : {}),
      products,
    };
    const body = JSON.stringify(payload);
    const idempotencyKey = unanswered.current.get(body) ?? crypto.randomUUID();
    unanswered.current.set(body, idempotencyKey);
    try {
      const res = await callErpFunction<ProductImportResult>('importProducts', payload, undefined, {
        idempotencyKey,
        timeoutMs: IMPORT_TIMEOUT_MS,
      });
      unanswered.current.delete(body);
      return res;
    } catch (err) {
      const answered =
        err instanceof ErpApiError && err.status >= 400 && err.status < 500 && err.status !== 409;
      if (answered) unanswered.current.delete(body);
      throw err;
    }
  };

  const runImport = async (dryRun: boolean) => {
    if (busy || items.length === 0) return;
    setBusy(true);
    const { result: res, error } = await runProductImport(
      items,
      (batch) => send(dryRun, batch),
      setDone,
      { dryRun },
    );
    setBusy(false);
    if (error) {
      toast.push(error instanceof Error ? error.message : 'Product import failed.', 'error');
      if (dryRun || res.rows.length === 0) return;
    }
    setResult(res);
    if (dryRun) {
      toast.push(
        `Preview ready: ${res.created} create, ${res.updated} update, ${res.failed} error(s).`,
        res.failed > 0 ? 'info' : 'success',
      );
      return;
    }
    invalidateErpResources(
      'entity:Product',
      'entity:Category',
      'entity:StockLevel',
      'entity:StockAdjustment',
    );
    toast.push(
      `Imported ${res.created + res.updated} products (${res.created} created, ${res.updated} updated).`,
      res.failed > 0 || error ? 'info' : 'success',
    );
    const saved = new Set(res.rows.filter((r) => !r.error).map((r) => r.row));
    const left = rows.filter((_, index) => !saved.has(index + 1));
    setRows(left);
    setCsvText(left.length > 0 ? Papa.unparse([headers, ...left].map((row) => [...row])) : '');
  };

  const outcomeColumns: DataTableColumn<ProductImportRowOutcome>[] = [
    { key: 'row', header: '#', render: (r) => <span className="erp-num">{r.row}</span> },
    { key: 'name', header: 'Product', render: (r) => r.name || '—' },
    { key: 'sku', header: 'SKU', render: (r) => <span className="font-mono">{r.sku || '—'}</span> },
    {
      key: 'action',
      header: 'Status',
      render: (r) => (
        <Chip
          tone={
            r.action === 'error'
              ? 'bad'
              : r.action === 'skip'
                ? 'default'
                : r.action === 'update'
                  ? 'warn'
                  : 'good'
          }
          icon={null}
        >
          {ROW_ACTIONS[r.action]}
        </Chip>
      ),
    },
    {
      key: 'details',
      header: 'Details',
      render: (r) => {
        if (r.error) return <span className="text-bad">{r.error}</span>;
        const parts: string[] = [];
        if (r.category_created) parts.push(`New category: ${r.category_created}`);
        if (r.stock_seeded) parts.push(`Opening stock: +${r.stock_seeded}`);
        if (r.note) parts.push(r.note);
        return parts.join(' · ') || (result?.dry_run ? 'Ready' : 'Saved');
      },
    },
  ];

  return (
    <ErpPage
      icon={UploadIcon}
      eyebrow="Catalog"
      title="Import products"
      description="Upload a CSV or Excel (.xlsx) catalog to create or update products, add missing categories, and set opening stock by location."
      actions={
        <>
          <Btn
            size="sm"
            variant="quiet"
            icon={<DownloadIcon className="size-3.5" />}
            onClick={() => downloadTemplate(productTemplateCsv(own))}
          >
            Download CSV template
          </Btn>
          <ButtonLink to={erpModulePath('catalog', '')}>Back to catalog</ButtonLink>
        </>
      }
    >
      <ErpStack>
        <ErpSection
          title="1. Upload file or paste CSV"
          description="Supports .csv and .xlsx files. Add columns such as stock:Downtown and stock:Mall to set opening stock in several locations at once."
          padded
        >
          <div className="space-y-4">
            <div className="flex flex-wrap items-center gap-3">
              <input
                ref={fileRef}
                type="file"
                accept=".csv,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                className="sr-only"
                aria-label="Upload CSV or Excel file"
                onChange={(e) => void handleFile(e)}
              />
              <Btn
                variant="primary"
                icon={<FileSpreadsheetIcon className="size-3.5" />}
                onClick={() => fileRef.current?.click()}
              >
                Choose CSV or XLSX file
              </Btn>
              <Btn variant="quiet" onClick={() => handlePasteChange(PRODUCT_TEMPLATE_CSV)}>
                Load sample catalog
              </Btn>
              {sourceName && (
                <span className={cn(chromeText.sm, 'text-ink2')}>
                  Loaded <strong>{sourceName}</strong> ({formatCount(rows.length)} rows)
                </span>
              )}
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <Field label="When a SKU is already in the catalog">
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={mode}
                  onChange={(e) => setMode(e.target.value as 'upsert' | 'create_only')}
                >
                  <option value="upsert">Update that product</option>
                  <option value="create_only">Leave it as it is and skip the row</option>
                </select>
              </Field>
              <Field
                label="Default location for opening stock"
                hint="Used for rows with an opening stock but no location."
              >
                <select
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={defaultWarehouseId}
                  onChange={(e) => setDefaultWarehouseId(e.target.value)}
                >
                  <option value="">None (use each row’s location)</option>
                  {warehouseList.map((w) => (
                    <option key={String(w.id)} value={String(w.id)}>
                      {String(w['name'] ?? w['code'] ?? w.id)}
                    </option>
                  ))}
                </select>
              </Field>
            </div>
            {warehouses.error && !warehouses.data && (
              <LoadFailed
                quiet
                what="the locations"
                error={warehouses.error}
                onRetry={warehouses.reload}
              />
            )}

            <Field label="Or paste CSV rows directly">
              <TextArea
                rows={4}
                value={csvText}
                onChange={(e) => handlePasteChange(e.target.value)}
                placeholder={PRODUCT_TEMPLATE_CSV}
                className="font-mono text-xs"
              />
            </Field>
          </div>
        </ErpSection>

        {headers.length > 0 && (
          <ErpSection
            title="2. Match columns"
            count={rows.length}
            description="Check which product field each column fills, then preview the result before you import."
            padded
          >
            <div className="space-y-4">
              {!hasNameColumn && (
                <Notice
                  badge="Required"
                  badgeTone="warning"
                  title="Choose the product name column"
                  description="Pick which column holds the product name before you preview or import."
                />
              )}
              {unreadable.length > 0 && (
                <Notice
                  badge="Fix first"
                  badgeTone="warning"
                  title={`${countOf(unreadable.length, 'cell')} cannot be read`}
                  description={`${unreadable.slice(0, 5).join(' ')}${unreadable.length > 5 ? ` And ${unreadable.length - 5} more.` : ''}`}
                />
              )}
              <ErpGrid min="13rem">
                {headers.map((header, idx) => {
                  const locCol = locationStockColumnOf(header);
                  return (
                    <Field
                      key={`${header}-${idx}`}
                      label={header || `Column ${idx + 1}`}
                      hint={
                        locCol
                          ? `Detected location stock: ${locCol}`
                          : rows[0]?.[idx]
                            ? `Sample: ${rows[0][idx]}`
                            : undefined
                      }
                      dense
                    >
                      <select
                        className={cn(INPUT_CLS, 'erp-select')}
                        aria-label={`Map column ${header || idx + 1}`}
                        value={mapping[idx] ?? ''}
                        onChange={(e) => {
                          const next = [...mapping];
                          next[idx] = e.target.value as ProductImportFieldKey;
                          setMapping(next);
                          setResult(null);
                        }}
                      >
                        {productImportFields(own).map((opt) => (
                          <option key={opt.key || '__skip'} value={opt.key}>
                            {opt.label}
                          </option>
                        ))}
                      </select>
                    </Field>
                  );
                })}
              </ErpGrid>

              <div className="flex flex-wrap gap-2 pt-2">
                <Btn
                  variant="quiet"
                  icon={<PlayIcon className="size-3.5" />}
                  disabled={busy || !hasNameColumn || items.length === 0 || unreadable.length > 0}
                  loading={busy}
                  onClick={() => void runImport(true)}
                >
                  Preview import
                </Btn>
                <Btn
                  variant="primary"
                  icon={<UploadIcon className="size-3.5" />}
                  disabled={busy || !hasNameColumn || items.length === 0 || unreadable.length > 0}
                  loading={busy}
                  onClick={() => void runImport(false)}
                >
                  {busy && items.length > IMPORT_BATCH
                    ? `${formatCount(done)} of ${formatCount(items.length)} done`
                    : `Import ${countOf(items.length, 'product')}`}
                </Btn>
              </div>
            </div>
          </ErpSection>
        )}

        {result && (
          <ErpSection
            title={result.dry_run ? 'Preview' : 'Import complete'}
            icon={CheckCircle2Icon}
            count={result.total}
            description={
              result.dry_run
                ? 'No changes have been saved yet. Check the rows below, then import.'
                : 'Your catalog and opening stock have been updated.'
            }
          >
            <div className="flex flex-wrap gap-2 px-4 py-3 text-xs">
              {!result.dry_run && rows.length > 0 && (
                <p className={cn(chromeText.sm, 'w-full text-ink2')}>
                  {`${countOf(rows.length, 'row')} not imported ${rows.length === 1 ? 'is' : 'are'} left above. Fix what is wrong and import again.`}
                </p>
              )}
              <Chip tone="good" icon={null}>
                {result.dry_run ? `Will create: ${result.created}` : `Created: ${result.created}`}
              </Chip>
              <Chip tone="warn" icon={null}>
                {result.dry_run ? `Will update: ${result.updated}` : `Updated: ${result.updated}`}
              </Chip>
              {result.skipped > 0 && (
                <Chip tone="default" icon={null}>{`Skipped: ${result.skipped}`}</Chip>
              )}
              {result.failed > 0 && (
                <Chip tone="bad" icon={null}>{`Errors: ${result.failed}`}</Chip>
              )}
              {result.categories_created && result.categories_created.length > 0 && (
                <Chip tone="default" icon={null}>
                  {`New categories: ${result.categories_created.join(', ')}`}
                </Chip>
              )}
              {(result.stock_lines_posted ?? 0) > 0 && (
                <Chip tone="good" icon={null}>
                  {`Stock entries: ${result.stock_lines_posted}`}
                </Chip>
              )}
            </div>
            <DataTable
              label="Product import results"
              empty={{ title: 'The file has no products' }}
              columns={outcomeColumns}
              rows={[...result.rows]}
              rowKey={(r) => String(r.row)}
            />
          </ErpSection>
        )}
      </ErpStack>
    </ErpPage>
  );
}
